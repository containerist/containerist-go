package html

import (
	"os"
	"path/filepath"
)

// SkinLoader exposes per-CTN-type skin templates.
//
// LoadSkin returns the HTML template text for a given block type, or
// (_, false) if no skin exists for that type.
type SkinLoader interface {
	LoadSkin(typ string) (template string, ok bool)
}

// SkinLoaderFunc adapts a plain function to the SkinLoader interface.
type SkinLoaderFunc func(typ string) (string, bool)

// LoadSkin calls the underlying function.
func (f SkinLoaderFunc) LoadSkin(typ string) (string, bool) { return f(typ) }

// FileSkinLoader returns a SkinLoader that reads <dir>/<type>.html
// from disk on every call. The per-call read keeps edit-save-reload
// immediate in dev; kernel page caching makes it cheap.
func FileSkinLoader(dir string) SkinLoader {
	return SkinLoaderFunc(func(typ string) (string, bool) {
		b, err := os.ReadFile(filepath.Join(dir, typ+".html"))
		if err != nil {
			return "", false
		}
		return string(b), true
	})
}

// MapSkinLoader returns a SkinLoader backed by an in-memory map.
// Useful for tests and for skins shipped via go:embed.
func MapSkinLoader(templates map[string]string) SkinLoader {
	return SkinLoaderFunc(func(typ string) (string, bool) {
		t, ok := templates[typ]
		return t, ok
	})
}
