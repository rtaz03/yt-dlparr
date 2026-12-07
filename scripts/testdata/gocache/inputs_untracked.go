package ytdlptest

import (
	"os"
	"path/filepath"
	"runtime"
)

var inputs = os.DirFS(packageDir())

func packageDir() string {
	_, self, _, _ := runtime.Caller(0)
	return filepath.Dir(self)
}
