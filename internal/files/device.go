package files

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

var errNoDevice = errors.New("has no device ID")

func DeviceID(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("device of %s: %w", path, err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("%s %w", path, errNoDevice)
	}
	return deviceOf(st), nil
}
