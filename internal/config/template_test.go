package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateTemplate(t *testing.T) {
	tests := []struct {
		name string
		tmpl string
		ok   bool
	}{
		{"default", "%(title)s [%(id)s].%(ext)s", true},
		{"default video", "%(channel,uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s", true},
		{"default audio", "%(uploader|Unknown).80B/%(title)s [%(id)s].%(ext)s", true},
		{"subfolder", "%(uploader)s/%(title)s.%(ext)s", true},
		{"nested subfolders", "Music/%(uploader)s/%(album|Singles)s/%(title)s.%(ext)s", true},
		{"dots in name", "%(title)s...%(ext)s", true},
		{"empty", "", false},
		{"absolute", "/media/%(title)s.%(ext)s", false},
		{"backslash absolute", `\media\%(title)s.%(ext)s`, false},
		{"dotdot first", "../%(title)s.%(ext)s", false},
		{"dotdot middle", "a/../../%(title)s.%(ext)s", false},
		{"dotdot backslash", `a\..\%(title)s.%(ext)s`, false},
		{"type prefix", "thumbnail:%(title)s.%(ext)s", false},
		{"type prefix pl", "pl_video:%(title)s.%(ext)s", false},
		{"drive letter", "C:%(title)s.%(ext)s", false},
		{"no ext", "%(title)s", false},
		{"other ext", "%(title)s.mp3", false},
		{"ext without dot", "%(title)s%(ext)s", false},
		{"ext not last", "%(title)s.%(ext)s.part", false},
		{"only ext", ".%(ext)s", false},
		{"folder then only ext", "a/.%(ext)s", false},
		{"control character", "%(title)s\n.%(ext)s", false},
		{"nul", "%(title)s\x00.%(ext)s", false},
		{"dash prefix ok", "-%(title)s.%(ext)s", true},
		{"env var expands to an absolute path", "$HOME/%(title)s.%(ext)s", false},
		{"braced env var", "${HOME}/%(title)s.%(ext)s", false},
		{"env var in a folder", "a/$HOME/%(title)s.%(ext)s", false},
		{"home folder", "~/%(title)s.%(ext)s", false},
		{"other user's home folder", "~root/%(title)s.%(ext)s", false},
		{"tilde inside a name ok", "a~b/%(title)s.%(ext)s", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateTemplate(tt.tmpl)
			if tt.ok {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}
