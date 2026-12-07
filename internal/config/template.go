package config

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

var (
	errControlChars = errors.New("must not contain control characters")
	errNotRelative  = errors.New("must be relative to the save folder")
	errTypePrefix   = errors.New(`must not start with a "type:" prefix`)
	errDotDot       = errors.New(`must not contain a ".." segment`)
	errNoExt        = errors.New(`must end in ".%(ext)s"`)
	errNoName       = errors.New(`must have a file name before ".%(ext)s"`)
	errExpands      = errors.New(`must not contain "$" or start with "~", which yt-dlp expands`)
)

const extSuffix = ".%(ext)s"

var typePrefix = regexp.MustCompile(`^\w+:`)

func ValidateTemplate(t string) error {
	switch {
	case t == "":
		return errEmpty
	case strings.ContainsFunc(t, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return errControlChars
	case strings.HasPrefix(t, "/") || strings.HasPrefix(t, `\`):
		return errNotRelative
	case typePrefix.MatchString(t):
		return errTypePrefix
	case strings.Contains(t, "$") || strings.HasPrefix(t, "~"):
		return errExpands
	}
	segments := strings.FieldsFunc(t, func(r rune) bool { return r == '/' || r == '\\' })
	if slices.Contains(segments, "..") {
		return errDotDot
	}
	if !strings.HasSuffix(t, extSuffix) {
		return errNoExt
	}
	if last := segments[len(segments)-1]; last == extSuffix {
		return errNoName
	}
	return nil
}
