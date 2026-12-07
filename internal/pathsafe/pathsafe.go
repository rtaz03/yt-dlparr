package pathsafe

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

var ErrUnsafeName = errors.New("unsafe path name")

func Join(root, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") || filepath.IsAbs(name) {
		return "", fmt.Errorf("%w: %q", ErrUnsafeName, name)
	}
	root = filepath.Clean(root)
	joined := filepath.Join(root, name)
	if joined == root || !Within(root, joined) {
		return "", fmt.Errorf("%w: %q", ErrUnsafeName, name)
	}
	return joined, nil
}

func Within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
