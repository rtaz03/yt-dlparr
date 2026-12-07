package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

var fixturesDir string

const (
	hugeMetaSentinel = "SENTINEL-huge-description-5e1d"
	hugeMetaBytes    = 1<<20 + 4096

	timeScale = 10
	maxGap    = 200 * time.Millisecond
	ppSilence = 2 * time.Second

	mergeChunks     = 10
	mergeChunkBytes = 50 << 10
	mergeChunkGap   = 150 * time.Millisecond

	hangChildArg    = "--fake-hang-child"
	hangPIDsFile    = "fake-hang.pids"
	hangSigtermFile = "fake-hang.sigterm"
	orphanPIDsFile  = "fake-orphan.pids"
)

func main() {
	name := filepath.Base(os.Args[0])
	args := os.Args[1:]
	switch name {
	case "ffmpeg":
		os.Exit(tool(args, "ffmpeg version 9.1-fake Copyright (c) the fake authors"))
	case "deno":
		os.Exit(tool(args, "deno 2.9.8 (fake)"))
	default:
		os.Exit(ytdlp(args))
	}
}

func tool(args []string, version string) int {
	if len(args) == 1 && (args[0] == "-version" || args[0] == "--version") {
		fmt.Println(version)
		return 0
	}
	fmt.Fprintln(os.Stderr, "fake: only -version is supported")
	return 1
}

type options struct {
	paths, output, url, cookies string
	audioOnly                   bool
	query                       url.Values
	rules                       map[string]*regexp.Regexp
}

func ytdlp(args []string) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("2026.12.06")
		return 0
	}
	if len(args) == 2 && args[0] == hangChildArg {
		hangChild(args[1])
		return 0
	}
	var o options
	for i, a := range args {
		switch {
		case a == "--":
			if i+1 < len(args) {
				o.url = args[i+1]
			}
		case strings.HasPrefix(a, "--paths="):
			o.paths = strings.TrimPrefix(a, "--paths=")
		case strings.HasPrefix(a, "--output="):
			o.output = strings.TrimPrefix(a, "--output=")
		case strings.HasPrefix(a, "--cookies="):
			o.cookies = strings.TrimPrefix(a, "--cookies=")
		case strings.HasPrefix(a, "--parse-metadata=_%("):
			name, re, ok := folderRule(strings.TrimPrefix(a, "--parse-metadata="))
			if ok {
				if o.rules == nil {
					o.rules = map[string]*regexp.Regexp{}
				}
				o.rules[name] = re
			}
		case a == "-x":
			o.audioOnly = true
		}
		if a == "--" {
			break
		}
	}
	if o.url == "" {
		fmt.Fprintln(os.Stderr, "Usage: yt-dlp [OPTIONS] URL [URL...]\n\nyt-dlp: error: You must provide at least one URL.")
		return 2
	}
	u, err := url.Parse(o.url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: fake: bad URL: %v\n", err)
		return 1
	}
	o.query = u.Query()
	scenario := path.Base(u.Path)
	switch scenario {
	case "hang":
		return hang(o)
	case "orphan":
		return orphan(o)
	case "slow-pp":
		return slowPostprocess(o)
	case "slow-merge":
		return slowMerge(o)
	case "cookies-warning":
		return cookiesWarning(o)
	case "escape":
		return escape(o)
	case "huge-meta":
		return hugeMeta()
	case "echo-url":
		return echoURL(u)
	case "cookies-check":
		if code, ok := cookiesCheck(o); !ok {
			return code
		}
		scenario = "video"
		if o.audioOnly {
			scenario = "audio"
		}
	}
	file, err := fixture(scenario)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fake yt-dlp: unknown scenario %q: %v\n", scenario, err)
		return 2
	}
	return replay(file, o)
}

func fixture(scenario string) (string, error) {
	if scenario == "" || strings.ContainsAny(scenario, `/\`) || strings.HasPrefix(scenario, ".") {
		return "", errors.New("invalid name")
	}
	for _, name := range []string{scenario, "synthetic-" + scenario} {
		p := filepath.Join(fixturesDir, name+".jsonl")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no fixture")
}

type record struct {
	MS   *int64 `json:"ms"`
	FD   int    `json:"fd"`
	Line string `json:"line"`
	Exit *int   `json:"exit"`
}

func replay(file string, o options) int {
	f, err := os.Open(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	defer func() { _ = f.Close() }()

	staging := o.paths
	if staging == "" {
		staging, _ = os.Getwd()
	}
	escaped := jsonInner(staging)

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	var first, prev int64 = -1, 0
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var r record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			fmt.Fprintln(os.Stderr, "fake yt-dlp: bad fixture line:", err)
			return 2
		}
		if r.Exit != nil {
			return *r.Exit
		}
		if r.MS != nil {
			if first < 0 {
				first, prev = *r.MS, *r.MS
			}
			gap := time.Duration(*r.MS-prev) * time.Millisecond / timeScale
			time.Sleep(min(max(gap, 0), maxGap))
			prev = *r.MS
		}
		line := r.Line
		if strings.HasPrefix(line, "YTDLPARR_") {
			line = strings.ReplaceAll(line, "{{STAGING}}", escaped)
		} else {
			line = strings.ReplaceAll(line, "{{STAGING}}", staging)
		}
		if strings.HasPrefix(line, "YTDLPARR_F ") {
			line, err = writeFile(line, staging, o)
			if err != nil {
				fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
				return 1
			}
		}
		out := os.Stdout
		if r.FD == 2 {
			out = os.Stderr
		}
		_, _ = fmt.Fprintln(out, line)
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	fmt.Fprintln(os.Stderr, "fake yt-dlp: fixture has no exit record")
	return 2
}

var recorded = regexp.MustCompile(`^(.*) \[([^\]]+)\]\.([^./]+)$`)

var field = regexp.MustCompile(`%\(([a-z_,]+)(?:\|([^)]*))?\)(?:s|\.([0-9]+)B)`)

var folderRuleArg = regexp.MustCompile(`^_%\(([a-z_]+)\)s:(\^\(\?P<[a-z_]+>_\).*)$`)

func folderRule(arg string) (string, *regexp.Regexp, bool) {
	m := folderRuleArg.FindStringSubmatch(arg)
	if m == nil {
		return "", nil, false
	}
	re, err := regexp.Compile(strings.ReplaceAll(m[2], `\Z`, `\z`))
	if err != nil {
		return "", nil, false
	}
	return m[1], re, true
}

func (o options) value(name string, recorded map[string]string) (string, bool) {
	v, ok := recorded[name]
	if !ok {
		vs, has := o.query[name]
		if !has {
			return "", false
		}
		v = vs[0]
	}
	if re, ok := o.rules[name]; ok && v != "" && re.MatchString("_"+v) {
		v = "_"
	}
	return v, true
}

func (o options) render(template string, recorded map[string]string) string {
	return field.ReplaceAllStringFunc(template, func(s string) string {
		m := field.FindStringSubmatch(s)
		for _, name := range strings.Split(m[1], ",") {
			if v, ok := o.value(name, recorded); ok && v != "" {
				return strings.NewReplacer("/", "⧸", ":", "：").Replace(cutBytes(v, m[3]))
			}
		}
		if strings.Contains(s, "|") {
			return m[2]
		}
		return "NA"
	})
}

func writeFile(line, staging string, o options) (string, error) {
	var p string
	if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "YTDLPARR_F ")), &p); err != nil {
		return "", fmt.Errorf("bad file line: %w", err)
	}
	if m := recorded.FindStringSubmatch(filepath.Base(p)); m != nil && o.output != "" {
		rel := o.render(o.output, map[string]string{"title": m[1], "id": m[2], "ext": m[3]})
		p = filepath.Join(staging, filepath.FromSlash(rel))
	}
	rel, err := filepath.Rel(staging, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("file %q is outside %q", p, staging)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return "", err
	}
	content := "fake media for " + filepath.Base(p) + "\n"
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		return "", err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return "YTDLPARR_F " + string(b), nil
}

func jsonInner(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

func cookiesCheck(o options) (int, bool) {
	if o.cookies == "" {
		fmt.Fprintln(os.Stderr, "ERROR: fake: cookies-check needs --cookies")
		return 1, false
	}
	info, err := os.Stat(o.cookies)
	if err != nil || !info.Mode().IsRegular() {
		fmt.Fprintln(os.Stderr, "ERROR: fake: cookies-check: the --cookies file does not exist")
		return 1, false
	}
	f, err := os.OpenFile(o.cookies, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake: cookies-check: can't write the cookies file back")
		return 1, false
	}
	_, werr := f.WriteString("# written back by the fake yt-dlp\n")
	if cerr := f.Close(); werr != nil || cerr != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake: cookies-check: can't write the cookies file back")
		return 1, false
	}
	return 0, true
}

func hang(o options) int {
	signal.Ignore(syscall.SIGTERM)
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	record := ""
	if o.paths != "" {
		record = filepath.Join(o.paths, hangSigtermFile)
	}
	child := exec.CommandContext(context.Background(), self, hangChildArg, record)
	child.Stderr = os.Stderr
	ready, err := child.StdoutPipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	if err := child.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	if _, err := bufio.NewReader(ready).ReadString('\n'); err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp: child not ready:", err)
		return 2
	}
	if o.paths != "" {
		pids := fmt.Sprintf("%d %d\n", os.Getpid(), child.Process.Pid)
		if err := writeInPaths(o.paths, hangPIDsFile, pids); err != nil {
			fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
			return 2
		}
	}
	fmt.Println(`YTDLPARR_P {"status":"downloading","downloaded":1,"total":100,"estimate":null,"speed":null,"eta":null,"frag":null,"frags":null,"format":"251"}`)
	for {
		time.Sleep(time.Hour)
	}
}

func hangChild(record string) {
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	fmt.Println("ready")
	for range term {
		if record != "" {
			_ = os.WriteFile(record, []byte("SIGTERM\n"), 0o600)
		}
	}
}

func orphan(o options) int {
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	child := exec.CommandContext(context.Background(), self, hangChildArg, "")
	child.Stdout = os.Stdout
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	if o.paths != "" {
		pids := fmt.Sprintf("%d %d\n", os.Getpid(), child.Process.Pid)
		if err := writeInPaths(o.paths, orphanPIDsFile, pids); err != nil {
			fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
			return 2
		}
	}
	return 0
}

func slowPostprocess(o options) int {
	fmt.Println(`YTDLPARR_P {"status":"finished","downloaded":100,"total":100,"estimate":null,"speed":null,"eta":null,"frag":null,"frags":null,"format":"251"}`)
	fmt.Fprintln(os.Stderr, `YTDLPARR_PP {"status":"started","pp":"ExtractAudio"}`)
	time.Sleep(ppSilence)
	fmt.Fprintln(os.Stderr, `YTDLPARR_PP {"status":"finished","pp":"ExtractAudio"}`)
	b, err := json.Marshal(filepath.Join(o.paths, "Slow Postprocessing [slowpp].mp3"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	line, err := writeFile("YTDLPARR_F "+string(b), o.paths, o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
		return 1
	}
	fmt.Println(line)
	return 101
}

func slowMerge(o options) int {
	base := filepath.Join(o.paths, "Slow Merge [slowmerge]")
	video, audio, temp := base+".f299.mp4", base+".f140.m4a", base+".temp.mp4"
	if err := os.MkdirAll(o.paths, 0o750); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
		return 1
	}
	for name, size := range map[string]int{video: 8 * mergeChunkBytes, audio: 2 * mergeChunkBytes} {
		if err := os.WriteFile(name, make([]byte, size), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
			return 1
		}
	}
	fmt.Printf("YTDLPARR_P {\"status\":\"finished\",\"downloaded\":%d,\"total\":%d,\"estimate\":null,\"speed\":null,\"eta\":null,\"frag\":null,\"frags\":null,\"format\":\"299\",\"vcodec\":\"avc1.64002A\",\"acodec\":\"none\"}\n", 8*mergeChunkBytes, 8*mergeChunkBytes)
	fmt.Printf("YTDLPARR_P {\"status\":\"finished\",\"downloaded\":%d,\"total\":%d,\"estimate\":null,\"speed\":null,\"eta\":null,\"frag\":null,\"frags\":null,\"format\":\"140\",\"vcodec\":\"none\",\"acodec\":\"mp4a.40.2\"}\n", 2*mergeChunkBytes, 2*mergeChunkBytes)
	fmt.Println(`YTDLPARR_PP {"status":"started","pp":"Merger"}`)
	fmt.Printf("[Merger] Merging formats into %q\n", base+".mp4")
	out, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
		return 1
	}
	for range mergeChunks {
		time.Sleep(mergeChunkGap)
		if _, err := out.Write(make([]byte, mergeChunkBytes)); err != nil {
			_ = out.Close()
			fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
			return 1
		}
	}
	if err := out.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
		return 1
	}
	for _, name := range []string{video, audio, temp} {
		_ = os.Remove(name)
	}
	fmt.Println(`YTDLPARR_PP {"status":"finished","pp":"Merger"}`)
	b, err := json.Marshal(base + ".mp4")
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	line, err := writeFile("YTDLPARR_F "+string(b), o.paths, o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
		return 1
	}
	fmt.Println(line)
	return 101
}

func escape(o options) int {
	ext := "mp4"
	if o.audioOnly {
		ext = "mp3"
	}
	if err := os.MkdirAll(o.paths, 0o750); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
		return 1
	}
	p := filepath.Join(filepath.Dir(o.paths), "Escaped [escape]."+ext)
	if err := os.WriteFile(p, []byte("fake media that left its folder\n"), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR: fake:", err)
		return 1
	}
	b, err := json.Marshal(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake yt-dlp:", err)
		return 2
	}
	fmt.Println("YTDLPARR_F " + string(b))
	return 101
}

func cookiesWarning(o options) int {
	b, err := os.ReadFile(o.cookies)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake: cookies-warning needs a readable --cookies file")
		return 1
	}
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fmt.Fprintf(os.Stderr, "WARNING: skipping cookie file entry due to LoadError('invalid expires at fake'): %q\n", line+"\n")
	}
	fmt.Fprintln(os.Stderr, "fake: giving up after the cookie warnings")
	return 1
}

func echoURL(u *url.URL) int {
	base := path.Base(u.Path)
	full := u.String()
	fmt.Printf("[generic] Extracting URL: %s\n", full)
	short := base + "?" + u.RawQuery
	if i := strings.LastIndex(short, "."); i > len(base) {
		short = short[:i]
	}
	fmt.Printf("[generic] %s: Downloading webpage\n", short)
	for pair := range strings.SplitSeq(u.RawQuery, "&") {
		fmt.Printf("[generic] %s?%s: Extracting information\n", base, pair)
	}
	if u.Fragment != "" {
		fmt.Printf("[generic] %s#%s: Extracting information\n", base, u.EscapedFragment())
	}
	fmt.Fprintf(os.Stderr, "ERROR: [generic] Unsupported URL: '%s'\n", full)
	return 1
}

func hugeMeta() int {
	description := hugeMetaSentinel + " " + strings.Repeat("x", hugeMetaBytes)
	fmt.Printf("YTDLPARR_M {\"title\": \"Huge\", \"description\": %q}\n", description)
	return 1
}

func writeInPaths(paths, name, content string) error {
	if err := os.MkdirAll(paths, 0o750); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(paths, name), []byte(content), 0o600)
}

func cutBytes(v, limit string) string {
	n, err := strconv.Atoi(limit)
	if err != nil || len(v) <= n {
		return v
	}
	for n > 0 && !utf8.RuneStart(v[n]) {
		n--
	}
	return v[:n]
}
