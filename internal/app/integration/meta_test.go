package integration_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnOversizedMetadataLineLeavesNoTraceOfItsDescription(t *testing.T) {
	const sentinel = "SENTINEL-huge-description-5e1d"
	f := newFolders(t)
	in := start(t, f, map[string]string{"YTDLPARR_LOG_LEVEL": "debug"})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, in.url+"/api/events", nil)
	require.NoError(t, err)
	stream, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = stream.Body.Close() }()
	require.Equal(t, http.StatusOK, stream.StatusCode)

	r, err := in.do(t, http.MethodPost, "/api/jobs",
		`{"url": "https://fixtures.invalid/huge-meta", "options": {"audioOnly": false, "saveToServer": true, "embedMetadata": true}}`)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, r.status, string(r.body))
	var j job
	require.NoError(t, json.Unmarshal(r.body, &j))

	var events strings.Builder
	sc := bufio.NewScanner(stream.Body)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := sc.Text()
		events.WriteString(line + "\n")
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, j.ID) && strings.Contains(line, `"state":"failed"`) {
			break
		}
	}
	require.NoError(t, sc.Err())

	one, err := in.get(t, "/api/jobs/"+j.ID)
	require.NoError(t, err)
	all, err := in.get(t, "/api/jobs")
	require.NoError(t, err)
	in.shutdown(t)
	store, err := os.ReadFile(filepath.Join(f.data, "jobs.jsonl"))
	require.NoError(t, err)

	require.NotEmpty(t, in.logs.Find("yt-dlp argv"), "debug lines were captured")
	for name, text := range map[string]string{
		"events":  events.String(),
		"job":     string(one.body),
		"jobs":    string(all.body),
		"store":   string(store),
		"created": string(r.body),
	} {
		assert.NotContains(t, text, sentinel, name)
		assert.NotContains(t, text, "YTDLPARR_M", name)
	}
	assert.NotContains(t, in.logs.String(), sentinel)
	assert.NotContains(t, in.logs.String(), "YTDLPARR_M")
	assert.Empty(t, in.logs.Find("yt-dlp output"))
	assert.Contains(t, string(one.body), `"state":"failed"`)
}
