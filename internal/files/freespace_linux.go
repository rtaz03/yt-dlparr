package files

import "syscall"

func blockSize(st *syscall.Statfs_t) uint64 {
	if st.Frsize > 0 {
		return uint64(st.Frsize)
	}
	if st.Bsize > 0 {
		return uint64(st.Bsize)
	}
	return 0
}
