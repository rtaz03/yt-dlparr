package testutil

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
)

type LogRecord struct {
	Level   slog.Level
	Message string
	Attrs   map[string]string
	keys    []string
}

func (r LogRecord) String() string {
	var b strings.Builder
	b.WriteString(r.Message)
	for _, k := range r.keys {
		b.WriteString(" " + k + "=" + r.Attrs[k])
	}
	return b.String()
}

type LogCapture struct {
	Level slog.Leveler

	mu   sync.Mutex
	recs []LogRecord
}

func (c *LogCapture) Enabled(ctx context.Context, l slog.Level) bool {
	return captureHandler{root: c}.Enabled(ctx, l)
}

func (c *LogCapture) Handle(ctx context.Context, r slog.Record) error {
	return captureHandler{root: c}.Handle(ctx, r)
}

func (c *LogCapture) WithAttrs(attrs []slog.Attr) slog.Handler {
	return captureHandler{root: c}.WithAttrs(attrs)
}

func (c *LogCapture) WithGroup(name string) slog.Handler {
	return captureHandler{root: c}.WithGroup(name)
}

func (c *LogCapture) Records() []LogRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.recs)
}

func (c *LogCapture) Find(msg string) []LogRecord {
	var out []LogRecord
	for _, r := range c.Records() {
		if r.Message == msg {
			out = append(out, r)
		}
	}
	return out
}

func (c *LogCapture) FindWith(msg, key, value string) []LogRecord {
	var out []LogRecord
	for _, r := range c.Find(msg) {
		if v, ok := r.Attrs[key]; ok && v == value {
			out = append(out, r)
		}
	}
	return out
}

func (c *LogCapture) String() string {
	var b strings.Builder
	for _, r := range c.Records() {
		b.WriteString(r.String() + "\n")
	}
	return b.String()
}

type prefixed struct {
	prefix string
	attr   slog.Attr
}

type captureHandler struct {
	root   *LogCapture
	prefix string
	attrs  []prefixed
}

func (h captureHandler) Enabled(_ context.Context, l slog.Level) bool {
	return h.root.Level == nil || l >= h.root.Level.Level()
}

func (h captureHandler) Handle(_ context.Context, r slog.Record) error {
	rec := LogRecord{Level: r.Level, Message: r.Message, Attrs: map[string]string{}}
	add := func(prefix string, a slog.Attr) { flatten(&rec, prefix, a) }
	for _, a := range h.attrs {
		add(a.prefix, a.attr)
	}
	r.Attrs(func(a slog.Attr) bool {
		add(h.prefix, a)
		return true
	})
	h.root.mu.Lock()
	defer h.root.mu.Unlock()
	h.root.recs = append(h.root.recs, rec)
	return nil
}

func flatten(rec *LogRecord, prefix string, a slog.Attr) {
	v := a.Value.Resolve()
	if v.Kind() == slog.KindGroup {
		p := prefix
		if a.Key != "" {
			p += a.Key + "."
		}
		for _, g := range v.Group() {
			flatten(rec, p, g)
		}
		return
	}
	k := prefix + a.Key
	if _, seen := rec.Attrs[k]; !seen {
		rec.keys = append(rec.keys, k)
	}
	rec.Attrs[k] = v.String()
}

func (h captureHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := h
	out.attrs = slices.Clone(h.attrs)
	for _, a := range attrs {
		out.attrs = append(out.attrs, prefixed{prefix: h.prefix, attr: a})
	}
	return out
}

func (h captureHandler) WithGroup(name string) slog.Handler {
	out := h
	out.prefix = h.prefix + name + "."
	return out
}
