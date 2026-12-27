package files

import (
	"path/filepath"
	"strings"
)

// FileIcon chooses the default glyph for a leaf. A submodule has its own.
func FileIcon(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return "image"
	case ".go", ".c", ".h", ".cpp", ".rs", ".py", ".js", ".ts", ".tsx", ".java", ".sh", ".json", ".toml", ".yaml", ".yml":
		return "code"
	default:
		return "file"
	}
}
