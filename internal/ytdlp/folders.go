package ytdlp

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	outputHomePart          = "_"
	folderValuePattern      = `[\W_]*\.[\W_]*\Z`
	restrictedFolderPattern = `[^A-Za-z0-9]+\Z`
)

var (
	templateKey = regexp.MustCompile(`%(%|\(([^)]*)\))`)
	fieldName   = regexp.MustCompile(`^[A-Za-z_]\w*`)
)

func OutputDir(jobDir, template string) string {
	parts := append([]string{jobDir}, slices.Repeat([]string{outputHomePart}, strings.Count(template, "/"))...)
	return filepath.Join(parts...)
}

func folderFields(template string) []string {
	last := strings.LastIndex(template, "/")
	var fields []string
	for _, m := range templateKey.FindAllStringSubmatchIndex(template, -1) {
		if m[0] > last || m[4] < 0 {
			continue
		}
		key := template[m[4]:m[5]]
		key, _, _ = strings.Cut(key, "&")
		key, _, _ = strings.Cut(key, "|")
		for alt := range strings.SplitSeq(key, ",") {
			if f := fieldName.FindString(alt); f != "" && !slices.Contains(fields, f) {
				fields = append(fields, f)
			}
		}
	}
	return fields
}

func folderRules(template string, restricted bool) []string {
	pattern := folderValuePattern
	if restricted {
		pattern = restrictedFolderPattern
	}
	var a []string
	for _, f := range folderFields(template) {
		a = append(a, "--parse-metadata=_%("+f+")s:^(?P<"+f+">_)"+pattern)
	}
	return a
}
