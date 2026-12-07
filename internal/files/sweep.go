package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const tempPattern = ".*" + tempSuffix

func Sweep(stagingDir string, owned map[string]bool, saveDirs ...string) (int, error) {
	var errs []error
	removed, err := sweepStaging(stagingDir, owned)
	if err != nil {
		errs = append(errs, err)
	}
	for _, dir := range saveDirs {
		if dir == "" {
			continue
		}
		n, err := sweepTemp(dir)
		removed += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	return removed, errors.Join(errs...)
}

func sweepStaging(root string, owned map[string]bool) (int, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var errs []error
	removed := 0
	for _, e := range entries {
		if !jobIDName(e.Name()) || e.IsDir() && owned[e.Name()] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil {
			errs = append(errs, err)
			continue
		}
		removed++
	}
	return removed, errors.Join(errs...)
}

func sweepTemp(dir string) (int, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()

	var errs []error
	removed := 0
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
			switch err := root.Remove(path); {
			case err == nil:
				removed++
			case !errors.Is(err, fs.ErrNotExist):
				errs = append(errs, err)
			}
		}
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return removed, errors.Join(errs...)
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
