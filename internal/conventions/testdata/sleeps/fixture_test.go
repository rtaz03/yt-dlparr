package fixture

import (
	"testing"
	"time"
)

func TestWaitsForRealTime(t *testing.T) {
	<-time.After(time.Second)
}

func TestTicks(t *testing.T) {
	<-time.Tick(time.Second)
}

func TestAllowed(t *testing.T) {
	<-time.After(time.Second)
}

func TestTimeoutInASelect(t *testing.T) {
	done := make(chan struct{})
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}
