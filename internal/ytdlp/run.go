package ytdlp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	ringLines      = 200
	errorTailLines = 5
	maxErrorLines  = 5
	maxErrorBytes  = 2048
	maxLineBytes   = 64 * 1024
	redacted       = "<redacted>"

	cookieWarningPrefix = "WARNING: skipping cookie file entry"
	tagPrefix           = "YTDLPARR_"

	cookiesPlaceholder = "<cookies>"
	cookiesFlag        = "--cookies="
	cookiesWord        = "--cookies"
	endOfFlags         = "--"
	commandName        = "yt-dlp"

	logKeyPID     = "pid"
	logKeyLine    = "line"
	logKeyCommand = "command"
	logKeyJob     = "job_id"
)

type jobIDKey struct{}

func WithJobID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, jobIDKey{}, id)
}

var (
	ErrMultipleFiles = errors.New("yt-dlp reported more than one file")
	ErrNoFile        = errors.New("yt-dlp reported no file")
)

type Runner struct {
	Binary    string
	Env       []string
	Proxy     string
	KillGrace time.Duration
	Log       *slog.Logger
}

type Result struct {
	ExitCode    int
	Files       []string
	ErrorText   string
	Err         error
	LiveSkipped bool
}

func (r Result) Succeeded() bool {
	return r.Err == nil && (r.ExitCode == 0 || r.ExitCode == 101) && len(r.Files) == 1
}

func (r Runner) Run(ctx context.Context, argv []string, on func(Event)) Result {
	if err := ctx.Err(); err != nil {
		return Result{ExitCode: -1, Err: err}
	}
	grace := r.KillGrace
	hide := redactor(r.Proxy)
	forLog := logRedactor(argv)

	outR, outW, err := os.Pipe()
	if err != nil {
		return Result{ExitCode: -1, Err: err}
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		closeAll(outR, outW)
		return Result{ExitCode: -1, Err: err}
	}
	defer closeAll(outR, errR)

	cmd := exec.CommandContext(context.WithoutCancel(ctx), r.Binary, argv...) //nolint:gosec // argv comes from BuildArgv's allowlist.
	cmd.Env = append(slices.Clone(r.Env), proxyEnv(r.Proxy)...)
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	cmd.Stdout = outW
	cmd.Stderr = errW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	startErr := cmd.Start()
	closeAll(outW, errW)
	if startErr != nil {
		return Result{ExitCode: -1, Err: startErr}
	}
	pgid := cmd.Process.Pid
	if r.Log != nil {
		r.Log.DebugContext(ctx, "yt-dlp argv", withJob(ctx, slog.Int(logKeyPID, pgid), slog.String(logKeyCommand, debugCommand(argv, hide)))...)
	}

	lines := make(chan string, 64)
	var readers sync.WaitGroup
	for _, f := range []*os.File{outR, errR} {
		readers.Go(func() { readLines(f, lines) })
	}
	go func() {
		readers.Wait()
		close(lines)
	}()

	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()

	var signalled atomic.Bool
	killerDone := make(chan struct{})
	go func() {
		defer close(killerDone)
		select {
		case <-exited:
			return
		case <-ctx.Done():
		}
		if isClosed(exited) {
			return
		}
		signalled.Store(true)
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		t := time.NewTimer(grace)
		defer t.Stop()
		select {
		case <-exited:
		case <-t.C:
			if !isClosed(exited) {
				_ = syscall.Kill(-pgid, syscall.SIGKILL)
			}
		}
	}()

	var (
		res   Result
		ring  = newRing()
		exitC = exited
		drain <-chan time.Time
		timer *time.Timer
	)
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for lines != nil {
		select {
		case line, ok := <-lines:
			if !ok {
				lines = nil
				continue
			}
			ev, tagged := ParseLine(line)
			switch {
			case tagged:
			case strings.HasPrefix(line, tagPrefix):
				ev = OutputEvent{}
			default:
				ev = r.untagged(ctx, pgid, hide(capLine(strings.TrimSuffix(line, "\r"))), forLog, ring, &res)
			}
			if fe, ok := ev.(FileEvent); ok {
				res.Files = append(res.Files, fe.Path)
			}
			if on != nil {
				on(ev)
			}
		case <-exitC:
			exitC = nil
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			timer = time.NewTimer(grace)
			drain = timer.C
		case <-drain:
			drain = nil
			closeAll(outR, errR)
		}
	}
	<-exited
	if exitC != nil {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}
	<-killerDone

	res.ExitCode = cmd.ProcessState.ExitCode()
	res.ErrorText = ring.errorText()
	switch {
	case signalled.Load():
		res.Err = ctx.Err()
	case len(res.Files) > 1:
		res.Err = ErrMultipleFiles
	case len(res.Files) == 0 && (res.ExitCode == 0 || res.ExitCode == 101):
		res.Err = ErrNoFile
	}
	return res
}

func (r Runner) untagged(ctx context.Context, pid int, line string, forLog *strings.Replacer, ring *ring, res *Result) Event {
	if strings.HasPrefix(line, cookieWarningPrefix) {
		return OutputEvent{}
	}
	if r.Log != nil {
		r.Log.DebugContext(ctx, "yt-dlp output", withJob(ctx, slog.Int(logKeyPID, pid), slog.String(logKeyLine, redactForLog(line, forLog)))...)
	}
	if IsLiveSkip(line) {
		res.LiveSkipped = true
	}
	if !IsChatter(line) {
		ring.push(line)
	}
	if retry, ok := ParseRetry(line); ok {
		return retry
	}
	return OutputEvent{}
}

func withJob(ctx context.Context, attrs ...any) []any {
	if id, ok := ctx.Value(jobIDKey{}).(string); ok {
		return append([]any{slog.String(logKeyJob, id)}, attrs...)
	}
	return attrs
}

var proxyEnvKeys = []string{"http_proxy", "https_proxy", "all_proxy", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"}

func proxyEnv(proxy string) []string {
	if proxy == "" {
		return nil
	}
	env := make([]string, 0, len(proxyEnvKeys))
	for _, k := range proxyEnvKeys {
		env = append(env, k+"="+proxy)
	}
	return env
}

func redactor(secret string) func(string) string {
	if secret == "" {
		return func(s string) string { return s }
	}
	secrets := []string{secret}
	if u, err := url.Parse(secret); err == nil && u.User != nil {
		if pw, ok := u.User.Password(); ok && pw != "" {
			secrets = append(secrets, pw)
		}
		if _, raw, ok := strings.Cut(u.User.String(), ":"); ok && raw != "" {
			secrets = append(secrets, raw)
		}
	}
	pairs := make([]string, 0, 2*len(secrets))
	for _, s := range secrets {
		pairs = append(pairs, s, redacted)
	}
	replacer := strings.NewReplacer(pairs...)
	return replacer.Replace
}

func logRedactor(argv []string) *strings.Replacer {
	var pairs []string
	for i, a := range argv {
		if p, ok := strings.CutPrefix(a, cookiesFlag); ok && p != "" {
			pairs = append(pairs, p, cookiesPlaceholder)
		}
		if a != endOfFlags || i+1 >= len(argv) {
			continue
		}
		u, err := url.Parse(argv[i+1])
		if err != nil || u.RawQuery == "" {
			continue
		}
		pairs = append(pairs, u.RawQuery, redacted)
		if q, err := url.QueryUnescape(u.RawQuery); err == nil && q != u.RawQuery {
			pairs = append(pairs, q, redacted)
		}
	}
	return strings.NewReplacer(pairs...)
}

var urlTail = regexp.MustCompile(`([?#])[^\s"']+`)

func redactForLog(s string, forLog *strings.Replacer) string {
	return urlTail.ReplaceAllString(forLog.Replace(s), "${1}"+redacted)
}

var sentinelFlags = []string{"--progress-template=", "--print="}

func debugCommand(argv []string, hide func(string) string) string {
	var cookies []string
	for i, a := range argv {
		if a == endOfFlags {
			break
		}
		if p, ok := strings.CutPrefix(a, cookiesFlag); ok && p != "" {
			cookies = append(cookies, p, cookiesPlaceholder)
		}
		if a == cookiesWord && i+1 < len(argv) && argv[i+1] != "" {
			cookies = append(cookies, argv[i+1], cookiesPlaceholder)
		}
	}
	hideCookies := strings.NewReplacer(cookies...)
	words := []string{commandName}
	positional := false
	for _, a := range argv {
		switch {
		case positional:
			words = append(words, RedactURL(a))
		case a == endOfFlags:
			positional = true
			words = append(words, a)
		case slices.ContainsFunc(sentinelFlags, func(f string) bool { return strings.HasPrefix(a, f) }):
		default:
			words = append(words, hide(hideCookies.Replace(a)))
		}
	}
	return shellQuote(words)
}

var bareWord = regexp.MustCompile(`^[A-Za-z0-9_./-][A-Za-z0-9_./:=,@%+-]*$`)

func shellQuote(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		if bareWord.MatchString(w) {
			quoted[i] = w
			continue
		}
		quoted[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

func readLines(f *os.File, out chan<- string) {
	br := bufio.NewReaderSize(f, maxLineBytes)
	var buf []byte
	for {
		chunk, err := br.ReadSlice('\n')
		start := buf
		if len(start) == 0 {
			start = chunk
		}
		limit := maxLineBytes
		if bytes.HasPrefix(start, []byte(prefixMeta)) {
			limit = maxMetaLineBytes
		}
		if room := limit - len(buf); room > 0 {
			buf = append(buf, chunk[:min(len(chunk), room)]...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if len(buf) > 0 {
			out <- strings.TrimSuffix(string(buf), "\n")
		}
		buf = buf[:0]
		if cap(buf) > maxLineBytes {
			buf = nil
		}
		if err != nil {
			return
		}
	}
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func closeAll(files ...*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

type ring struct {
	lines []string
	next  int
	full  bool
}

func newRing() *ring { return &ring{lines: make([]string, ringLines)} }

func (r *ring) push(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	r.lines[r.next] = line
	r.next = (r.next + 1) % len(r.lines)
	if r.next == 0 {
		r.full = true
	}
}

func (r *ring) ordered() []string {
	if !r.full {
		return r.lines[:r.next]
	}
	return slices.Concat(r.lines[r.next:], r.lines[:r.next])
}

func (r *ring) errorText() string {
	var all, errs []string
	for _, l := range r.ordered() {
		l = clean(l, maxLineBytes)
		if l == "" {
			continue
		}
		all = append(all, l)
		if strings.HasPrefix(l, "ERROR:") && len(errs) < maxErrorLines {
			errs = append(errs, l)
		}
	}
	if len(errs) == 0 {
		errs = all[max(0, len(all)-errorTailLines):]
	}
	return capBytes(strings.Join(errs, "\n"), maxErrorBytes)
}

const ellipsis = "…"

func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n - len(ellipsis)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimSpace(s[:cut]) + ellipsis
}

func capLine(s string) string {
	if len(s) <= maxLineBytes {
		return s
	}
	cut := maxLineBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
