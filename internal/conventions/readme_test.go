package conventions_test

import (
	"bytes"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rtaz03/yt-dlparr/internal/config"
)

var usageEnvRE = regexp.MustCompile(`\(env (YTDLPARR_[A-Z0-9_]+)`)

func usageEnvVars(t *testing.T) []string {
	t.Helper()
	var buf bytes.Buffer
	config.Usage(&buf)
	var names []string
	for _, m := range usageEnvRE.FindAllStringSubmatch(buf.String(), -1) {
		names = append(names, m[1])
	}
	require.NotEmpty(t, names, "config.Usage printed no env vars")
	return names
}

func markdownTables(md string) [][]string {
	var tables [][]string
	var rows []string
	flush := func() {
		if len(rows) > 2 {
			tables = append(tables, rows[2:])
		}
		rows = nil
	}
	for line := range strings.SplitSeq(md, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "|") {
			rows = append(rows, line)
			continue
		}
		flush()
	}
	flush()
	return tables
}

func firstCell(row string) string {
	cells := strings.Split(strings.Trim(row, "|"), "|")
	return strings.Trim(strings.TrimSpace(cells[0]), "`")
}

func settingsTableViolations(md string, want []string) []string {
	var found [][]string
	for _, rows := range markdownTables(md) {
		var names []string
		for _, r := range rows {
			names = append(names, firstCell(r))
		}
		if slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(n, "YTDLPARR_") }) {
			found = append(found, names)
		}
	}
	if len(found) != 1 {
		return []string{"want exactly one settings table (first column of YTDLPARR_ env vars)"}
	}
	got := found[0]
	var bad []string
	for _, w := range want {
		if !slices.Contains(got, w) {
			bad = append(bad, w+": missing from the settings table")
		}
	}
	for _, g := range got {
		if !slices.Contains(want, g) {
			bad = append(bad, g+": in the settings table but not printed by config.Usage")
		}
	}
	if bad == nil && !slices.Equal(got, want) {
		bad = append(bad, "settings table rows are not in config.Usage order: "+strings.Join(want, ", "))
	}
	return bad
}

func TestReadmeSettingsTableMatchesConfigUsage(t *testing.T) {
	md := readFile(t, repoRoot(t), "README.md")
	assert.Empty(t, settingsTableViolations(string(md), usageEnvVars(t)))
}

func TestReadmeSettingsCheckCatchesFixture(t *testing.T) {
	md := readFile(t, filepath.Join("testdata", "readme"), "README.md")
	want := []string{"YTDLPARR_AUDIO_DIR", "YTDLPARR_DATA_DIR", "YTDLPARR_PORT"}
	assert.Equal(t, []string{"YTDLPARR_DATA_DIR: missing from the settings table"}, settingsTableViolations(string(md), want))
	assert.Equal(t, []string{"settings table rows are not in config.Usage order: YTDLPARR_PORT, YTDLPARR_AUDIO_DIR"},
		settingsTableViolations(string(md), []string{"YTDLPARR_PORT", "YTDLPARR_AUDIO_DIR"}))
	assert.Equal(t, []string{"want exactly one settings table (first column of YTDLPARR_ env vars)"},
		settingsTableViolations("# Empty\n", want))
}

func agentsMentions(md string) []string {
	var bad []string
	for i, line := range strings.Split(md, "\n") {
		if strings.Contains(strings.ToLower(line), "agents.md") {
			bad = append(bad, "line "+strconv.Itoa(i+1)+": mentions AGENTS.md; link CONTRIBUTING.md instead")
		}
	}
	return bad
}

func TestReadmeNeverMentionsAgentsMD(t *testing.T) {
	assert.Empty(t, agentsMentions(string(readFile(t, repoRoot(t), "README.md"))))
}

func TestReadmeAgentsCheckCatchesFixture(t *testing.T) {
	md := readFile(t, filepath.Join("testdata", "readme", "agents"), "README.md")
	assert.Equal(t, []string{"line 5: mentions AGENTS.md; link CONTRIBUTING.md instead"}, agentsMentions(string(md)))
}
