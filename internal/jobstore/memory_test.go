package jobstore_test

import (
	"testing"

	"github.com/rtaz03/yt-dlparr/internal/jobstore"
	"github.com/rtaz03/yt-dlparr/internal/jobstore/jobstoretest"
)

func TestMemory(t *testing.T) {
	jobstoretest.Run(t, func(*testing.T) jobstoretest.Store { return jobstore.NewMemory() })
}
