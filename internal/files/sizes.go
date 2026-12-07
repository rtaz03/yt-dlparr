package files

import (
	"io/fs"
	"os"
	"path/filepath"
)

func Sizes(dir string) (map[string]int64, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	sizes := map[string]int64{}
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		if info, infoErr := d.Info(); infoErr == nil {
			sizes[filepath.FromSlash(p)] = info.Size()
		}
		return nil
	})
	return sizes, err
}
