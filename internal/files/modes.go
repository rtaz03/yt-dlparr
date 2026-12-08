package files

import "io/fs"

const (
	defaultFileMode fs.FileMode = 0o644
	defaultDirMode  fs.FileMode = 0o755
)

type Modes struct {
	File fs.FileMode
	Dir  fs.FileMode
}

func ModesFor(umask fs.FileMode) Modes {
	return Modes{File: 0o666 &^ umask, Dir: 0o777 &^ umask}
}

func (m Modes) file() fs.FileMode {
	if m.File == 0 {
		return defaultFileMode
	}
	return m.File
}

func (m Modes) dir() fs.FileMode {
	if m.Dir == 0 {
		return defaultDirMode
	}
	return m.Dir
}
