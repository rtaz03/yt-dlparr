package conventions_test

import (
	"path"
	"regexp"
	"strings"
)

type foundComment struct {
	Line       int
	Text       string
	Start, End int
}

type commentKind int

const (
	kindNone commentKind = iota
	kindGo
	kindShell
	kindJust
	kindDockerfile
	kindHash
	kindSlash
	kindCSS
	kindHTML
)

var (
	shellDirective  = regexp.MustCompile(`^(#!/|# renovate: datasource=|# shellcheck source=\S+$|# shellcheck disable=SC\d+ # \S)`)
	dockerDirective = regexp.MustCompile(`^# ((syntax|escape|check)=|renovate: datasource=)`)
	yamlDirective   = regexp.MustCompile(`^(# yaml-language-server: \$schema=\S+|# v\d+(\.\d+)+)$`)
	slashDirective  = regexp.MustCompile(`^(// biome-ignore \S+: \S|/// <reference )`)
	heredocStart    = regexp.MustCompile(`<<-?\s*(?:'([A-Za-z_]+)'|"([A-Za-z_]+)"|([A-Za-z_]+))`)
)

var untrackedDirs = []string{"test-results", "playwright-report", "coverage", ".claude"}

func commentKindOf(rel string) commentKind {
	base := path.Base(rel)
	switch {
	case strings.HasPrefix(rel, orvalDir),
		strings.Contains("/"+rel, "/testdata/"),
		strings.HasPrefix(rel, "docker/ffmpeg/fixtures/"),
		base == "package-lock.json":
		return kindNone
	}
	for _, d := range untrackedDirs {
		if strings.HasPrefix(rel, d+"/") || strings.Contains(rel, "/"+d+"/") {
			return kindNone
		}
	}
	switch ext := path.Ext(base); {
	case base == "justfile":
		return kindJust
	case strings.HasPrefix(base, "Dockerfile") && ext == "":
		return kindDockerfile
	case ext == ".go":
		return kindGo
	case ext == ".sh", strings.HasPrefix(rel, ".githooks/"):
		return kindShell
	case ext == ".yaml", ext == ".yml", ext == ".toml", ext == ".dockerignore",
		base == ".gitignore", base == ".gitattributes", base == ".editorconfig", base == ".npmrc", base == ".nvmrc":
		return kindHash
	case ext == ".ts", ext == ".tsx", ext == ".mjs", ext == ".js", ext == ".json", ext == ".jsonc":
		return kindSlash
	case ext == ".css":
		return kindCSS
	case ext == ".html":
		return kindHTML
	}
	return kindNone
}

func isDirective(kind commentKind, text string) bool {
	switch kind {
	case kindShell, kindJust:
		return shellDirective.MatchString(text)
	case kindDockerfile:
		return dockerDirective.MatchString(text)
	case kindHash:
		return yamlDirective.MatchString(text)
	case kindSlash, kindCSS:
		return slashDirective.MatchString(text)
	case kindNone, kindGo, kindHTML:
		return false
	}
	return false
}

func scanComments(kind commentKind, src string) []foundComment {
	switch kind {
	case kindShell, kindJust:
		return scanHash(src, hashShell)
	case kindDockerfile:
		return scanHash(src, hashDockerfile)
	case kindHash:
		return scanHash(src, hashYAML)
	case kindSlash:
		return scanSlash(src, false)
	case kindCSS:
		return scanSlash(src, true)
	case kindHTML:
		return scanHTML(src)
	case kindNone, kindGo:
		return nil
	}
	return nil
}

type hashLang int

const (
	hashShell hashLang = iota
	hashDockerfile
	hashYAML
)

func scanHash(src string, lang hashLang) []foundComment {
	var out []foundComment
	var heredocEnd string
	var stack []byte
	lineStart := 0
	for i, line := range strings.Split(src, "\n") {
		offset := lineStart
		lineStart += len(line) + 1
		if heredocEnd != "" {
			if strings.TrimLeft(line, "\t") == heredocEnd {
				heredocEnd = ""
			}
			continue
		}
		start := len(line) - len(strings.TrimLeft(line, " \t"))
		if start == len(line) || line[start] != '#' {
			start = scanHashLine(line, &stack, lang)
		}
		if start >= 0 {
			out = append(out, foundComment{Line: i + 1, Text: strings.TrimRight(line[start:], " \t\r"), Start: offset + start, End: offset + len(line)})
			continue
		}
		if m := heredocStart.FindStringSubmatch(line); lang == hashShell && m != nil {
			heredocEnd = m[1] + m[2] + m[3]
		}
	}
	return out
}

func scanHashLine(line string, stack *[]byte, lang hashLang) int {
	push := func(c byte) { *stack = append(*stack, c) }
	pop := func() { *stack = (*stack)[:len(*stack)-1] }
	for j := 0; j < len(line); j++ {
		c, next, top := line[j], byte(0), byte(0)
		if j+1 < len(line) {
			next = line[j+1]
		}
		if len(*stack) > 0 {
			top = (*stack)[len(*stack)-1]
		}
		switch {
		case top == '\'':
			if c == '\'' {
				pop()
			}
		case top == '$', top == '`':
			if c == '\\' {
				j++
			} else if c == '\'' && top == '$' || c == '`' && top == '`' {
				pop()
			}
		case top == '"':
			switch {
			case c == '\\':
				j++
			case c == '"':
				pop()
			case lang != hashYAML && c == '$' && next == '(':
				push('(')
				j++
			case lang != hashYAML && c == '`':
				push('`')
			}
		case c == '\\':
			j++
		case c == '#' && (j == 0 || strings.ContainsRune(" \t;&|(", rune(line[j-1]))):
			return j
		case lang == hashYAML:
			if (c == '\'' || c == '"') && (j == 0 || strings.ContainsRune(" \t[{,", rune(line[j-1]))) {
				push(c)
			}
		case c == '$' && next == '\'':
			push('$')
			j++
		case c == '$' && next == '(', c == '(' && top == '(':
			push('(')
			if c == '$' {
				j++
			}
		case c == ')' && top == '(':
			pop()
		case c == '\'' || c == '"' || c == '`':
			push(c)
		}
	}
	return -1
}

func scanHTML(src string) []foundComment {
	var out []foundComment
	for rest, offset := src, 0; ; {
		i := strings.Index(rest, "<!--")
		if i < 0 {
			return out
		}
		end := strings.Index(rest[i:], "-->")
		if end < 0 {
			end = len(rest) - i - 3
		}
		out = append(out, foundComment{Line: 1 + strings.Count(src[:offset+i], "\n"), Text: rest[i : i+end+3], Start: offset + i, End: offset + i + end + 3})
		rest, offset = rest[i+end+3:], offset+i+end+3
	}
}

type slashScanner struct {
	src  string
	css  bool
	pos  int
	line int
	out  []foundComment
}

func scanSlash(src string, css bool) []foundComment {
	s := &slashScanner{src: src, css: css, line: 1}
	s.code(false)
	return s.out
}

func (s *slashScanner) code(inTemplate bool) {
	depth := 0
	prev := byte(0)
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch {
		case c == '\n':
			s.line++
			s.pos++
		case c == ' ' || c == '\t' || c == '\r':
			s.pos++
		case c == '/' && s.next() == '/' && !s.css && prev != ':':
			s.lineComment()
			prev = 0
		case c == '/' && s.next() == '*':
			s.blockComment()
			prev = 0
		case c == '/' && !s.css && !endsExpression(prev):
			s.regex()
			prev = ')'
		case c == '\'' || c == '"':
			s.quoted(c)
			prev = c
		case c == '`' && !s.css:
			s.template()
			prev = c
		case c == '{':
			depth++
			s.pos++
			prev = c
		case c == '}' && inTemplate && depth == 0:
			return
		case c == '}':
			depth--
			s.pos++
			prev = c
		default:
			s.pos++
			prev = c
		}
	}
}

func (s *slashScanner) next() byte {
	if s.pos+1 < len(s.src) {
		return s.src[s.pos+1]
	}
	return 0
}

func endsExpression(prev byte) bool {
	return prev == '<' || prev == ')' || prev == ']' || prev == '}' || prev == '"' || prev == '\'' || prev == '`' ||
		prev == '_' || prev == '$' || prev >= '0' && prev <= '9' || prev >= 'a' && prev <= 'z' || prev >= 'A' && prev <= 'Z'
}

func (s *slashScanner) lineComment() {
	end := strings.IndexByte(s.src[s.pos:], '\n')
	if end < 0 {
		end = len(s.src) - s.pos
	}
	s.out = append(s.out, foundComment{Line: s.line, Text: strings.TrimRight(s.src[s.pos:s.pos+end], " \t\r"), Start: s.pos, End: s.pos + end})
	s.pos += end
}

func (s *slashScanner) blockComment() {
	end := strings.Index(s.src[s.pos+2:], "*/")
	if end < 0 {
		end = len(s.src) - s.pos - 4
	}
	text := s.src[s.pos : s.pos+end+4]
	s.out = append(s.out, foundComment{Line: s.line, Text: text, Start: s.pos, End: s.pos + end + 4})
	s.line += strings.Count(text, "\n")
	s.pos += end + 4
}

func (s *slashScanner) quoted(q byte) {
	start := s.pos + 1
	s.pos = start
	for s.pos < len(s.src) {
		switch s.src[s.pos] {
		case '\\':
			if s.next() == '\n' {
				s.line++
			}
			s.pos += 2
			continue
		case q:
			s.pos++
			return
		case '\n':
			s.pos = start
			return
		}
		s.pos++
	}
}

func (s *slashScanner) regex() {
	s.pos++
	inClass := false
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch {
		case c == '\\':
			s.pos += 2
			continue
		case c == '\n':
			return
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			s.pos++
			return
		}
		s.pos++
	}
}

func (s *slashScanner) template() {
	s.pos++
	for s.pos < len(s.src) {
		switch s.src[s.pos] {
		case '\\':
			s.pos += 2
			continue
		case '`':
			s.pos++
			return
		case '\n':
			s.line++
		case '$':
			if s.next() == '{' {
				s.pos += 2
				s.code(true)
				s.pos++
				continue
			}
		}
		s.pos++
	}
}
