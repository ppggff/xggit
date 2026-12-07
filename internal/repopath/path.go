// Package repopath validates repository-relative Git path values.
package repopath

import (
	"fmt"
	"path"
	"strings"
)

func Validate(name string) error {
	if name == "" || name == "." || name == ".." || path.IsAbs(name) || path.Clean(name) != name || strings.HasPrefix(name, "../") || strings.ContainsRune(name, 0) {
		return fmt.Errorf("请输入仓库内的完整相对文件路径")
	}
	return nil
}
