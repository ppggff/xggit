package preferencefile

import (
	"fmt"
	"path/filepath"
	"xggit/internal/durablefile"
)

func Write(path string, b []byte) error {
	if path == "" {
		return fmt.Errorf("设置文件路径不可用")
	}
	if err := durablefile.MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	return durablefile.Write(path, path+".tmp", b)
}
