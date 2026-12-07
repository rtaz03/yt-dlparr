package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const tempPattern = ".*" + tempSuffix

func Sweep(stagingDir string, owned map[string]bool, saveDirs ...string) error {
	var errs []error
	if err := sweepStaging(stagingDir, owned); err != nil {
		errs = append(errs, err)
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

func sweepStaging(root string, owned map[string]bool) error {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if !jobIDName(e.Name()) || e.IsDir() && owned[e.Name()] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil {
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
		ok, err := isTempName(d.Name())
		if err != nil {
			return err
		}
		if ok {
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

func isTempName(name string) (bool, error) {
	return filepath.Match(tempPattern, name)
}

func jobIDName(name string) bool {
	if len(name) != 36 {
		return false
	}
	for i := range len(name) {
		c := name[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}
