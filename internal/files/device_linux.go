package files

import "syscall"

func deviceOf(st *syscall.Stat_t) uint64 {
	return st.Dev
}
