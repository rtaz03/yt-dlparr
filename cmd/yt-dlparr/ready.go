package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

var (
	errNotWritable  = errors.New("not writable")
	errStarting     = errors.New("starting")
	errShuttingDown = errors.New("shutting down")
)

type folder struct {
	setting, path string
}

type folderCheck struct {
	folders []folder
	probe   func(dir string) error
	now     func() time.Time
	every   time.Duration
	log     *slog.Logger

	mu      sync.Mutex
	checked time.Time
	err     error
}

func (c *folderCheck) check(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if !c.checked.IsZero() && now.Sub(c.checked) < c.every {
		return c.err
	}
	c.checked = now
	var bad []string
	for _, f := range c.folders {
		if f.path == "" {
			continue
		}
		if err := c.probe(f.path); err != nil {
			c.log.WarnContext(ctx, "folder not writable", slog.String(logKeySetting, f.setting), slog.Any(logKeyErr, err))
			bad = append(bad, f.setting)
		}
	}
	c.err = nil
	if len(bad) > 0 {
		c.err = fmt.Errorf("%w: %s", errNotWritable, strings.Join(bad, ", "))
	}
	return c.err
}
