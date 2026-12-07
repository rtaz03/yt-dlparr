package ytdlp

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxURLBytes = 2048

const (
	ErrPlaylist    UserError = "Playlists and channels aren't supported yet. Paste a single video's URL."
	errURLEmpty    UserError = "Enter a video URL."
	errURLTooLong  UserError = "The URL is too long (at most 2048 bytes)."
	errURLControl  UserError = "The URL contains invalid characters."
	errURLNotHTTPS UserError = "Enter a full http:// or https:// URL."
	errURLUserInfo UserError = "Remove the user name and password from the URL."
)

var youtubeHosts = map[string]bool{
	"youtube.com":              true,
	"www.youtube.com":          true,
	"m.youtube.com":            true,
	"music.youtube.com":        true,
	"youtube-nocookie.com":     true,
	"www.youtube-nocookie.com": true,
	"youtu.be":                 true,
}

func ValidateURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	switch {
	case s == "":
		return "", errURLEmpty
	case len(s) > MaxURLBytes:
		return "", errURLTooLong
	case !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl):
		return "", errURLControl
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Opaque != "" || u.Host == "" || u.Hostname() == "" {
		return "", errURLNotHTTPS
	}
	if u.User != nil {
		return "", errURLUserInfo
	}
	if isPlaylistOrChannel(u) {
		return "", ErrPlaylist
	}
	return s, nil
}

func isPlaylistOrChannel(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	if !youtubeHosts[host] {
		return false
	}
	q := u.Query()
	hasVideo := q.Get("v") != ""
	path := strings.TrimSuffix(u.Path, "/")
	if host == "youtu.be" {
		hasVideo = hasVideo || path != ""
	}
	first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	switch {
	case host == "youtu.be":
	case first == "playlist", first == "channel", first == "c", first == "user":
		return true
	case strings.HasPrefix(first, "@"):
		return !hasVideo
	}
	return !hasVideo && q.Has("list")
}

func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return redacted
	}
	query := u.RawQuery != "" || u.ForceQuery
	u.User, u.Fragment, u.RawFragment, u.RawQuery, u.ForceQuery = nil, "", "", "", false
	if query {
		return u.String() + "?" + redacted
	}
	return u.String()
}

func URLHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
