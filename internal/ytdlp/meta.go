package ytdlp

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
)

const (
	prefixMeta = "YTDLPARR_M "

	maxTitleRunes = 300
	maxOtherRunes = 120
	maxDuration   = 100 * 365 * 24 * 3600

	maxDescriptionRunes = 20000
	maxMetaLineBytes    = 1 << 20

	uploadDateLayout = "20060102"
	premieredLayout  = "2006-01-02"
)

type Meta struct {
	Title           string `json:"title,omitempty"`
	Uploader        string `json:"uploader,omitempty"`
	DurationSeconds *int   `json:"durationSeconds,omitempty"`
	Site            string `json:"site,omitempty"`
	PlaylistTitle   string `json:"playlistTitle,omitempty"`
	PlaylistCount   *int   `json:"playlistCount,omitempty"`
}

type Details struct {
	ID           string
	ExtractorKey string
	UploadDate   string
	Description  string
}

type MetaEvent struct {
	Meta    Meta
	Details Details
}

func (MetaEvent) isEvent() {}

func (m Meta) IsZero() bool {
	return m == Meta{}
}

func (m Meta) Clone() Meta {
	if m.DurationSeconds != nil {
		m.DurationSeconds = new(*m.DurationSeconds)
	}
	if m.PlaylistCount != nil {
		m.PlaylistCount = new(*m.PlaylistCount)
	}
	return m
}

var siteNames = map[string]string{
	"Youtube":         "YouTube",
	"YoutubeTab":      "YouTube",
	"Vimeo":           "Vimeo",
	"SoundCloud":      "SoundCloud",
	"Bandcamp":        "Bandcamp",
	"BandcampAlbum":   "Bandcamp",
	"TwitchVod":       "Twitch",
	"TwitchClips":     "Twitch",
	"TwitchStream":    "Twitch",
	"Twitter":         "X",
	"TikTok":          "TikTok",
	"Instagram":       "Instagram",
	"Facebook":        "Facebook",
	"Reddit":          "Reddit",
	"Dailymotion":     "Dailymotion",
	"BiliBili":        "Bilibili",
	"Generic":         "",
	"HTML5MediaEmbed": "",
}

func parseMeta(payload string) (Event, bool) {
	var raw map[string]json.RawMessage
	if !isObject(payload) || json.Unmarshal([]byte(payload), &raw) != nil {
		return nil, false
	}
	key := jsonString(raw["extractor_key"])
	site, known := siteNames[key]
	if !known {
		site = key
	}
	return MetaEvent{Meta: Meta{
		Title:           clean(jsonString(raw["title"]), maxTitleRunes),
		Uploader:        clean(jsonString(raw["uploader"]), maxOtherRunes),
		DurationSeconds: jsonCount(raw["duration"], maxDuration),
		Site:            clean(site, maxOtherRunes),
		PlaylistTitle:   clean(jsonString(raw["playlist_title"]), maxOtherRunes),
		PlaylistCount:   jsonWhole(raw["playlist_count"]),
	}, Details: Details{
		ID:           clean(jsonString(raw["id"]), maxOtherRunes),
		ExtractorKey: clean(key, maxOtherRunes),
		UploadDate:   uploadDate(jsonString(raw["upload_date"])),
		Description:  cleanText(jsonString(raw["description"]), maxDescriptionRunes),
	}}, true
}

func uploadDate(s string) string {
	if len(s) != len(uploadDateLayout) {
		return ""
	}
	t, err := time.Parse(uploadDateLayout, s)
	if err != nil {
		return ""
	}
	return t.Format(premieredLayout)
}

func cleanText(s string, maxRunes int) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", " ")
	return clean(s, maxRunes, '\n')
}

func jsonString(r json.RawMessage) string {
	var s string
	if r == nil || json.Unmarshal(r, &s) != nil {
		return ""
	}
	return s
}

func jsonNumber(r json.RawMessage) (float64, bool) {
	var f float64
	if r == nil || json.Unmarshal(r, &f) != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return 0, false
	}
	return f, true
}

func jsonCount(r json.RawMessage, hi float64) *int {
	f, ok := jsonNumber(r)
	if !ok || f > hi {
		return nil
	}
	return new(int(math.Round(f)))
}

func jsonWhole(r json.RawMessage) *int {
	f, ok := jsonNumber(r)
	if !ok || f != math.Trunc(f) || f > math.MaxInt32 {
		return nil
	}
	return new(int(f))
}

func clean(s string, maxRunes int, keep ...rune) string {
	s = strings.ToValidUTF8(s, "�")
	s = strings.Map(func(r rune) rune {
		if (unicode.IsControl(r) && !slices.Contains(keep, r)) || isBidiControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxRunes {
		s = strings.TrimSpace(string(r[:maxRunes]))
	}
	return s
}

func isBidiControl(r rune) bool {
	switch {
	case r == 0x061C, r == 0x200E, r == 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E:
		return true
	case r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}
