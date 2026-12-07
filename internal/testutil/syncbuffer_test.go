package testutil_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rtaz03/yt-dlparr/internal/testutil"
)

func TestSyncBufferKeepsEveryConcurrentWrite(t *testing.T) {
	var b testutil.SyncBuffer
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			_, _ = b.Write([]byte("line\n"))
			_ = b.String()
		})
	}
	wg.Wait()
	assert.Equal(t, strings.Repeat("line\n", 50), b.String())
}
