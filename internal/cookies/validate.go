package cookies

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	MaxBytes = 200 * 1024
	fields   = 7
	httpOnly = "#HttpOnly_"

	expiryField = 4
)

type Reason string

const (
	ReasonTooLarge  Reason = "larger than 200 KiB"
	ReasonNotText   Reason = "not UTF-8 text without NUL bytes"
	ReasonNoEntries Reason = "no cookie entries"
	ReasonBadLine   Reason = "not a cookies.txt entry"
)

type InvalidError struct {
	Reason Reason
	Line   int
}

func (e *InvalidError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("cookies: line %d: %s", e.Line, e.Reason)
	}
	return "cookies: " + string(e.Reason)
}

func Validate(text string) error {
	if len(text) > MaxBytes {
		return &InvalidError{Reason: ReasonTooLarge}
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return &InvalidError{Reason: ReasonNotText}
	}
	entries := 0
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i < len(lines)-1 {
			line = strings.TrimSuffix(line, "\r")
		}
		switch {
		case strings.ContainsRune(line, '\r'):
			return badLine(i)
		case strings.HasPrefix(line, httpOnly) && strings.Count(line, "\t") == fields-1:
		case strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#"):
			continue
		case strings.Count(line, "\t") != fields-1:
			return badLine(i)
		}
		if !validExpiry(strings.Split(line, "\t")[expiryField]) {
			return badLine(i)
		}
		entries++
	}
	if entries == 0 {
		return &InvalidError{Reason: ReasonNoEntries}
	}
	return nil
}

func badLine(i int) error {
	return &InvalidError{Reason: ReasonBadLine, Line: i + 1}
}

func validExpiry(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
