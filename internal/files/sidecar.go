package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func WriteBeside(mainPath, ext string, data []byte) (path string, err error) {
	dir := filepath.Dir(mainPath)
	name := besideName(filepath.Base(mainPath), ext)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = root.Remove(name)
		}
	}()
	_, werr := f.Write(data)
	if err := errors.Join(werr, f.Close()); err != nil {
		return "", err
	}
	if err := root.Chmod(name, 0o644); err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func besideName(main, ext string) string {
	return strings.TrimSuffix(main, filepath.Ext(main)) + ext
}
