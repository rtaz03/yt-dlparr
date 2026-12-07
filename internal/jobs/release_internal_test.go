package jobs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReleasePanicsOnPendingWrites(t *testing.T) {
	m := &Manager{}
	m.mu.Lock()
	assert.NotPanics(t, m.release)

	m.mu.Lock()
	m.pending = append(m.pending, write{rec: Record{ID: "a"}})
	assert.PanicsWithError(t, errPendingAtRelease.Error(), m.release, "a plain unlock would drop the write")
	assert.True(t, m.mu.TryLock(), "the lock is released before the panic")
}
