package containerist

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LoadContainersFromDir registers every .txt file under dir as a static
// container on c. The container id is the path relative to dir with the
// .txt suffix stripped and separators normalized to "/" — so
// dir/pages/first-page.txt registers as "pages/first-page". This
// preserves the subdirectory in the id, allowing user mods to scope a
// namespace (e.g. "pages/") by prefix without inspecting the
// filesystem themselves.
//
// RegisterContainer also indexes the bare stem of each id, so callers
// can use Core.Ctn with just the filename (e.g. "first-page") when
// that stem is unique — see Core.Ctn for rules. Subdirectory-scoped
// enumeration still works; the stem fallback is purely additive.
//
// Typical usage: one call from main() at startup, after wire(c).
// A missing dir is not an error; it registers nothing and returns nil.
func LoadContainersFromDir(c *Core, dir string) error {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".txt") {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		id := strings.TrimSuffix(filepath.ToSlash(rel), ".txt")
		p := path
		c.RegisterContainer(id, func() (string, error) {
			data, err := os.ReadFile(p)
			return string(data), err
		})
		return nil
	})
}
