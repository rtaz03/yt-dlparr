package ytdlp

import (
	"encoding/json"
	"math"
	"strings"
)

const (
	prefixProgress    = "YTDLPARR_P "
	prefixPostprocess = "YTDLPARR_PP "
	prefixFile        = "YTDLPARR_F "
)

type Event interface {
	isEvent()
}

type ProgressEvent struct {
	Status     string
	Downloaded *float64
	Total      *float64
	Estimate   *float64
	Speed      *float64
	ETA        *float64
	Frag       *int
	Frags      *int
	Format     string
	VCodec     string
	ACodec     string
}

type PostprocessEvent struct {
	Status        string
	Postprocessor string
}

type FileEvent struct {
	Path string
}

type OutputEvent struct{}

func (ProgressEvent) isEvent()    {}
func (PostprocessEvent) isEvent() {}
func (FileEvent) isEvent()        {}
func (OutputEvent) isEvent()      {}

func ParseLine(line string) (Event, bool) {
	line = strings.TrimSuffix(line, "\r")
	switch {
	case strings.HasPrefix(line, prefixProgress):
		return parseProgress(line[len(prefixProgress):])
	case strings.HasPrefix(line, prefixPostprocess):
		var raw struct {
			Status *string `json:"status"`
			PP     *string `json:"pp"`
		}
		payload := line[len(prefixPostprocess):]
		if !isObject(payload) || json.Unmarshal([]byte(payload), &raw) != nil {
			return nil, false
		}
		return PostprocessEvent{Status: deref(raw.Status), Postprocessor: deref(raw.PP)}, true
	case strings.HasPrefix(line, prefixMeta):
		return parseMeta(line[len(prefixMeta):])
	case strings.HasPrefix(line, prefixFile):
		var path *string
		if err := json.Unmarshal([]byte(line[len(prefixFile):]), &path); err != nil || path == nil || *path == "" {
			return nil, false
		}
		return FileEvent{Path: *path}, true
	}
	return nil, false
}

func parseProgress(payload string) (Event, bool) {
	var raw struct {
		Status     *string  `json:"status"`
		Downloaded *float64 `json:"downloaded"`
		Total      *float64 `json:"total"`
		Estimate   *float64 `json:"estimate"`
		Speed      *float64 `json:"speed"`
		ETA        *float64 `json:"eta"`
		Frag       *float64 `json:"frag"`
		Frags      *float64 `json:"frags"`
		Format     *string  `json:"format"`
		VCodec     *string  `json:"vcodec"`
		ACodec     *string  `json:"acodec"`
	}
	if !isObject(payload) || json.Unmarshal([]byte(payload), &raw) != nil {
		return nil, false
	}
	return ProgressEvent{
		Status:     deref(raw.Status),
		Downloaded: raw.Downloaded,
		Total:      raw.Total,
		Estimate:   raw.Estimate,
		Speed:      raw.Speed,
		ETA:        raw.ETA,
		Frag:       toInt(raw.Frag),
		Frags:      toInt(raw.Frags),
		Format:     deref(raw.Format),
		VCodec:     deref(raw.VCodec),
		ACodec:     deref(raw.ACodec),
	}, true
}

func isObject(payload string) bool {
	return strings.HasPrefix(payload, "{")
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toInt(f *float64) *int {
	if f == nil || math.IsNaN(*f) || math.IsInf(*f, 0) || math.Abs(*f) > math.MaxInt32 {
		return nil
	}
	n := int(math.Round(*f))
	return &n
}
