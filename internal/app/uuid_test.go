package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewUUIDIsVersion4(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := newUUID()
		assert.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, id)
		assert.False(t, seen[id], "duplicate %s", id)
		seen[id] = true
	}
}

func TestNewNonceIsBase64Of128RandomBits(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		n := newNonce()
		assert.Regexp(t, `^[A-Za-z0-9_-]{22}$`, n)
		assert.False(t, seen[n], "duplicate %s", n)
		seen[n] = true
	}
}
