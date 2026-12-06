package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const tempPattern = ".*" + tempSuffix

func Sweep(dataDir string, saveDirs ...string) error {
	var errs []error
	for _, name := range []string{"staging", cookiesFolder} {
		if err := os.RemoveAll(filepath.Join(dataDir, name)); err != nil {
			errs = append(errs, err)
		}
	}
	for _, dir := range saveDirs {
		if dir == "" {
			continue
		}
		if err := sweepTemp(dir); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func sweepTemp(dir string) error {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	var errs []error
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if ok, _ := filepath.Match(tempPattern, d.Name()); ok {
			if err := root.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		}
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
