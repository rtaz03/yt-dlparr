package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/rtaz03/yt-dlparr/internal/logattr"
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
	failing map[string]bool
}

func (c *folderCheck) check(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if !c.checked.IsZero() && now.Sub(c.checked) < c.every {
		return c.err
	}
	c.checked = now
	if c.failing == nil {
		c.failing = map[string]bool{}
	}
	var bad []string
	for _, f := range c.folders {
		if f.path == "" {
			continue
		}
		err := c.probe(f.path)
		switch {
		case err != nil && !c.failing[f.setting]:
			c.log.WarnContext(ctx, "folder not writable", slog.String(logattr.Setting, f.setting), slog.Any(logattr.Err, err))
		case err == nil && c.failing[f.setting]:
			c.log.InfoContext(ctx, "folder writable again", slog.String(logattr.Setting, f.setting))
		}
		c.failing[f.setting] = err != nil
		if err != nil {
			bad = append(bad, f.setting)
		}
	}
	c.err = nil
	if len(bad) > 0 {
		c.err = fmt.Errorf("%w: %s", errNotWritable, strings.Join(bad, ", "))
	}
	return c.err
}
