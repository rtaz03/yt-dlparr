package nfo_test

import (
	"encoding/xml"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/nfo"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestRenderGolden(t *testing.T) {
	tests := []struct {
		name string
		meta nfo.Meta
	}{
		{
			name: "every-field",
			meta: nfo.Meta{
				Title: "Short Test Video 7 At 15 Seconds", Plot: "First line\nSecond line\n\nThird line",
				Premiered: "2021-08-31", Studio: "Test Uploader", Site: "Youtube", ID: "almHxrDJeuE",
			},
		},
		{
			name: "escaping",
			meta: nfo.Meta{
				Title: `<b>Tom & "Jerry"</b> 'live' 🎵`, Plot: "a < b && c > d ]]> </plot><plot>x",
				Studio: "שלום עולם", Site: "Youtube", ID: `"><x a="`,
			},
		},
		{
			name: "title-only",
			meta: nfo.Meta{Title: "Only a title"},
		},
		{
			name: "id-without-site",
			meta: nfo.Meta{Title: "T", ID: "abc"},
		},
		{
			name: "site-without-id",
			meta: nfo.Meta{Title: "T", Site: "Vimeo"},
		},
		{
			name: "other-site",
			meta: nfo.Meta{Title: "T", Site: "TwitchVod", ID: "v123"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := nfo.Render(tt.meta)
			require.NoError(t, err)
			path := filepath.Join("testdata", tt.name+".nfo")
			if *update {
				require.NoError(t, os.WriteFile(path, got, 0o600))
			}
			want, err := os.ReadFile(path) //nolint:gosec // the path names a golden file in testdata
			require.NoError(t, err)
			assert.Equal(t, string(want), string(got))
		})
	}
}

func TestRenderIsWellFormedAndRoundTrips(t *testing.T) {
	m := nfo.Meta{
		Title: `<b>Tom & "Jerry"</b> 🎵`, Plot: "line one\nline two ]]> </movie>", Premiered: "2024-01-31",
		Studio: "שלום & co", Site: "Youtube", ID: "x&y",
	}
	got, err := nfo.Render(m)
	require.NoError(t, err)
	var back struct {
		XMLName   xml.Name `xml:"movie"`
		Title     string   `xml:"title"`
		Plot      string   `xml:"plot"`
		Premiered string   `xml:"premiered"`
		Studio    string   `xml:"studio"`
		UniqueID  []struct {
			Type    string `xml:"type,attr"`
			Default string `xml:"default,attr"`
			Value   string `xml:",chardata"`
		} `xml:"uniqueid"`
	}
	require.NoError(t, xml.Unmarshal(got, &back))
	assert.Equal(t, m.Title, back.Title)
	assert.Equal(t, m.Plot, back.Plot)
	assert.Equal(t, m.Premiered, back.Premiered)
	assert.Equal(t, m.Studio, back.Studio)
	require.Len(t, back.UniqueID, 1)
	assert.Equal(t, "youtube", back.UniqueID[0].Type)
	assert.Equal(t, "true", back.UniqueID[0].Default)
	assert.Equal(t, "x&y", back.UniqueID[0].Value)
	assert.True(t, strings.HasPrefix(string(got), xml.Header))
}

func TestRenderEmptyMetaIsAnEmptyMovie(t *testing.T) {
	got, err := nfo.Render(nfo.Meta{})
	require.NoError(t, err)
	assert.Equal(t, xml.Header+"<movie></movie>\n", string(got))
}
