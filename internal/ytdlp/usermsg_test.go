package ytdlp

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var codePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

func TestUserErrorRendersItsTemplate(t *testing.T) {
	cases := []struct {
		name string
		msg  UserError
		want string
	}{
		{"no params", UserError{Code: CodeURLEmpty}, "Enter a video URL."},
		{"number", UserError{Code: CodeURLTooLong, Params: Params{"maxBytes": Number(2048)}}, "The URL is too long (at most 2048 bytes)."},
		{"text", UserError{Code: CodeSaveFolderMissing, Params: Params{"kind": Text("audio")}}, "No save folder is configured for audio."},
		{"param used in braces", UserError{Code: CodeCategoryUnknown, Params: Params{"category": Text(`"all"`)}}, `Unknown category "all".`},
		{"braces in a value stay", UserError{Code: CodeSaveFolderMissing, Params: Params{"kind": Text("{kind}")}}, "No save folder is configured for {kind}."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.msg.Detail())
			assert.Equal(t, tc.want, tc.msg.Error())
		})
	}
}

func TestEveryCodeHasATemplateWithNamedParams(t *testing.T) {
	require.NotEmpty(t, templates)
	for code, tmpl := range templates {
		assert.Regexp(t, codePattern, string(code))
		assert.NotEmpty(t, tmpl, code)
		for _, name := range TemplateParams(tmpl) {
			assert.Regexp(t, `^[a-z][A-Za-z0-9]*$`, name, code)
		}
	}
}

func TestTemplateParamsListsEachPlaceholderOnce(t *testing.T) {
	assert.Equal(t, []string{"a", "bC"}, TemplateParams("{a} and {bC}, then {a} again."))
	assert.Empty(t, TemplateParams("No placeholders."))
}

func TestUserErrorIsMatchesTheCode(t *testing.T) {
	var err error = UserError{Code: CodeCookiesBadLine, Params: Params{"line": Number(3)}}
	require.ErrorIs(t, err, UserError{Code: CodeCookiesBadLine})
	require.NotErrorIs(t, err, UserError{Code: CodeCookiesEmpty})
	require.NotErrorIs(t, err, errors.New("Line 3 isn't a cookies.txt entry."))
}

func TestUserErrorRoundTripsThroughJSON(t *testing.T) {
	in := UserError{Code: CodeFileTooLarge, Params: Params{"limit": Text("50M"), "n": Number(7)}}
	b, err := json.Marshal(in)
	require.NoError(t, err)
	assert.JSONEq(t, `{"code":"file_too_large","params":{"limit":"50M","n":7}}`, string(b))
	var out UserError
	require.NoError(t, json.Unmarshal(b, &out))
	assert.Equal(t, in, out)
	n, ok := out.Params["n"].Number()
	assert.True(t, ok)
	assert.Equal(t, 7, n)
	_, ok = out.Params["limit"].Number()
	assert.False(t, ok)
}

func TestParamRefusesOtherJSON(t *testing.T) {
	for _, raw := range []string{`true`, `null`, `1.5`, `[]`, `{}`} {
		var p Param
		assert.Error(t, json.Unmarshal([]byte(raw), &p), raw)
	}
}

func TestFieldErrorsDetails(t *testing.T) {
	f := FieldErrors{}
	f.set("url", UserError{Code: CodeURLEmpty})
	assert.Equal(t, map[string]string{"url": "Enter a video URL."}, f.Details())
}

func TestCodesAreSorted(t *testing.T) {
	codes := Codes()
	assert.Len(t, codes, len(templates))
	assert.True(t, slices.IsSorted(codes))
}
