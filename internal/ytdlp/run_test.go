package ytdlp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunSucceeded(t *testing.T) {
	tests := []struct {
		r    Result
		want bool
	}{
		{Result{ExitCode: 0, Files: []string{"a"}}, true},
		{Result{ExitCode: 101, Files: []string{"a"}}, true},
		{Result{ExitCode: 101}, false},
		{Result{ExitCode: 1, Files: []string{"a"}}, false},
		{Result{ExitCode: 2, Files: []string{"a"}}, false},
		{Result{ExitCode: -1, Files: []string{"a"}}, false},
		{Result{ExitCode: 0, Files: []string{"a", "b"}}, false},
		{Result{ExitCode: 0, Files: []string{"a"}, Err: context.Canceled}, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.r.Succeeded(), "%+v", tt.r)
	}
	assert.False(t, Result{ExitCode: 101, Err: ErrNoFile}.Succeeded())
}

func TestIsClosed(t *testing.T) {
	ch := make(chan struct{})
	require.False(t, isClosed(ch))
	close(ch)
	require.True(t, isClosed(ch))
}
