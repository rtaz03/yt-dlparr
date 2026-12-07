package files

import "syscall"

func deviceOf(st *syscall.Stat_t) uint64 {
	return uint64(uint32(st.Dev)) //nolint:gosec // device IDs are only compared for equality
}
