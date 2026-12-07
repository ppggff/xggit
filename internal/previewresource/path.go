package previewresource

import (
	"errors"
	"net/url"
	"path"
	"strings"
)

// ResolvePath treats a leading slash as repository root. It never produces a
// machine filesystem path or automatically loads external URLs.
func ResolvePath(document, destination string) (string, error) {
	u, err := url.Parse(destination)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || u.Path == "" || strings.ContainsAny(u.Path, "\x00\\") {
		return "", errors.New("不自动加载外部资源")
	}
	name := u.Path
	if strings.HasPrefix(name, "/") {
		name = strings.TrimPrefix(name, "/")
	} else {
		name = path.Join(path.Dir(document), name)
	}
	name = path.Clean(name)
	if name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) {
		return "", errors.New("非法仓库相对路径")
	}
	return name, nil
}
