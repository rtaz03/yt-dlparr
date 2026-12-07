package ytdlp

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubtitleLanguageListAllowsTenCodesAndRefusesEleven(t *testing.T) {
	codes := strings.Split(strings.Repeat("en,", maxSubtitleLangs), ",")[:maxSubtitleLangs]

	assert.True(t, validSubtitleLangs(strings.Join(codes, ",")))
	assert.False(t, validSubtitleLangs(strings.Join(append(codes, "en"), ",")))
}

func TestParseRetryNeedsAPositiveAttemptAndLimit(t *testing.T) {
	_, ok := ParseRetry("[download] Got error: boom. Retrying (0/3)...")
	assert.False(t, ok)
	_, ok = ParseRetry("[download] Got error: boom. Retrying (1/0)...")
	assert.False(t, ok)
	got, ok := ParseRetry("[download] Got error: boom. Retrying (1/1)...")
	require.True(t, ok)
	assert.Equal(t, RetryEvent{Attempt: 1, Max: 1}, got)
}

func TestJSONNumbersAcceptZeroAndRefuseNegatives(t *testing.T) {
	f, ok := jsonNumber(json.RawMessage("0"))
	assert.True(t, ok)
	assert.InDelta(t, 0, f, 0)
	_, ok = jsonNumber(json.RawMessage("-0.5"))
	assert.False(t, ok)
}

func TestJSONCountAndWholeStopAtTheirLimits(t *testing.T) {
	assert.Equal(t, 5, *jsonCount(json.RawMessage("5"), 5))
	assert.Nil(t, jsonCount(json.RawMessage("5.5"), 5))
	assert.Equal(t, math.MaxInt32, *jsonWhole(json.RawMessage("2147483647")))
	assert.Nil(t, jsonWhole(json.RawMessage("2147483648")))
	assert.Nil(t, jsonWhole(json.RawMessage("1.5")))
}

func TestToIntStopsAtInt32(t *testing.T) {
	limit := float64(math.MaxInt32)
	beyond := limit + 1
	assert.Equal(t, math.MaxInt32, *toInt(&limit))
	assert.Nil(t, toInt(&beyond))
}

func TestCleanKeepsExactlyTheRuneLimitAndDropsBidiControls(t *testing.T) {
	assert.Equal(t, "abc", clean("abc", 3))
	assert.Equal(t, "ab", clean("abc", 2))
	for _, r := range []rune{0x061C, 0x200E, 0x200F, 0x202A, 0x202E, 0x2066, 0x2069} {
		assert.Equal(t, "ab", clean("a"+string(r)+"b", 10), "U+%04X", r)
	}
	for _, r := range []rune{0x2029, 0x202F, 0x2065, 0x206A} {
		assert.Contains(t, clean("a"+string(r)+"b", 10), string(r), "U+%04X", r)
	}
}
