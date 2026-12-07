package conventions_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const issueTemplateDir = ".github/ISSUE_TEMPLATE/"

func ymlViolations(files []string) []string {
	var bad []string
	for _, f := range files {
		if strings.HasSuffix(f, ".yml") && !strings.HasPrefix(f, issueTemplateDir) {
			bad = append(bad, f+": use the .yaml extension")
		}
	}
	return bad
}

func TestNoRepoFileUsesTheYmlExtension(t *testing.T) {
	assert.Empty(t, ymlViolations(walkFiles(t, repoRoot(t), func(string) bool { return true })))
}

func TestYmlCheckCatchesFixture(t *testing.T) {
	files := walkFiles(t, filepath.Join("testdata", "yamlext"), func(string) bool { return true })
	assert.Equal(t, []string{"bad.yml: use the .yaml extension", "other/ISSUE_TEMPLATE/bug.yml: use the .yaml extension"}, ymlViolations(files))
}
