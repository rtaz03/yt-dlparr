package httpapi

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewRefusesMissingClockOrPing(t *testing.T) {
	assert.PanicsWithValue(t, errNoClock, func() { newHarness(t, func(d *Deps) { d.Now = nil }) })
	for _, ping := range []time.Duration{0, -time.Second} {
		assert.PanicsWithValue(t, errNoPing, func() { newHarness(t, func(d *Deps) { d.Ping = ping }) })
	}
}
