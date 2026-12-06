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

type UserError string

func (e UserError) Error() string { return string(e) }

func Validate(text string) error {
	if len(text) > MaxBytes {
		return UserError("Cookies must be at most 200 KiB.")
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return UserError("Cookies must be UTF-8 text without NUL bytes.")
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
		return UserError("No cookies found. Export cookies.txt while signed in.")
	}
	return nil
}

func badLine(i int) error {
	return UserError(fmt.Sprintf("Line %d isn't a cookies.txt entry. Export the file again in Netscape format.", i+1))
}

func validExpiry(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
