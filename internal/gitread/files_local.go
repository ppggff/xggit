package gitread

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type localFiles struct {
	openFile func(*os.Root, string) (*os.File, error) // isolated race-injection seam
}

// Walk directory handles rather than resolving user-relative paths globally.
// Compare inode identities after OpenRoot because os.Root may follow an in-root
// symlink; rejected replacements must not turn into a different parent directory.
func safeLocalParent(ctx context.Context, root repositoryRoot, name string) (*os.Root, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if err := validateRootName(root, name); err != nil {
		return nil, "", err
	}
	// Preserve POSIX byte names; filepath.Localize requires UTF-8. On Windows
	// also reject separators/reserved host names inside a single Git component.
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return nil, "", errors.New("非法本地仓库相对路径")
	}
	for _, part := range strings.Split(name, "/") {
		if filepath.Base(part) != part || !filepath.IsLocal(part) {
			return nil, "", errors.New("路径不能表示为本地文件名")
		}
	}
	dir, err := os.OpenRoot(root.path)
	if err != nil {
		return nil, "", err
	}
	parts := strings.Split(name, "/")
	for _, part := range parts[:len(parts)-1] {
		if err = ctx.Err(); err != nil {
			dir.Close()
			return nil, "", err
		}
		st, e := dir.Lstat(part)
		if e != nil {
			dir.Close()
			return nil, "", e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			dir.Close()
			return nil, "", errors.New("仓库路径不允许目录符号链接")
		}
		child, e := dir.OpenRoot(part)
		if e != nil {
			dir.Close()
			return nil, "", e
		}
		actual, e := child.Stat(".")
		dir.Close()
		if e != nil || !os.SameFile(st, actual) {
			child.Close()
			return nil, "", errors.New("仓库目录在读取时已变化")
		}
		dir = child
	}
	return dir, parts[len(parts)-1], nil
}

func (fs localFiles) Read(ctx context.Context, root repositoryRoot, name string, limit int) ([]byte, error) {
	dir, leaf, err := safeLocalParent(ctx, root, name)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	st, err := dir.Lstat(leaf)
	if err != nil {
		return nil, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		if root.purpose == commonRoot {
			return nil, errors.New("仓库元数据不是普通文件")
		}
		value, err := dir.Readlink(leaf)
		if len(value) > limit {
			return nil, ErrLimit
		}
		if err == nil {
			err = ctx.Err()
		}
		return []byte(value), err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("不是普通文件")
	}
	if st.Size() > int64(limit) {
		return nil, ErrLimit
	}
	f, actual, err := fs.openRegular(dir, leaf, st)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if actual.Size() > int64(limit) {
		return nil, ErrLimit
	}
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx, f}, int64(limit)+1))
	if len(data) > limit {
		return nil, ErrLimit
	}
	if err == nil {
		err = ctx.Err()
	}
	return data, err
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

func (localFiles) Size(ctx context.Context, root repositoryRoot, name string) (int64, error) {
	dir, leaf, err := safeLocalParent(ctx, root, name)
	if err != nil {
		return 0, err
	}
	defer dir.Close()
	st, err := dir.Lstat(leaf)
	if err != nil {
		return 0, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		if root.purpose == commonRoot {
			return 0, errors.New("仓库元数据不是普通文件")
		}
		value, err := dir.Readlink(leaf)
		if err == nil {
			err = ctx.Err()
		}
		return int64(len(value)), err
	}
	if !st.Mode().IsRegular() {
		return 0, errors.New("不是普通文件")
	}
	return st.Size(), ctx.Err()
}

func (localFiles) SubmodulePath(ctx context.Context, root repositoryRoot, name string) (string, error) {
	dir, leaf, err := safeLocalParent(ctx, root, name)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	st, err := dir.Lstat(leaf)
	if err != nil {
		return "", err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("子模块路径不是工作区内的目录")
	}
	child, err := dir.OpenRoot(leaf)
	if err != nil {
		return "", err
	}
	defer child.Close()
	actual, err := child.Stat(".")
	if err != nil || !os.SameFile(st, actual) {
		return "", errors.New("子模块目录在读取时已变化")
	}
	if _, err = child.Lstat(".git"); err != nil {
		return "", err
	}
	canonical, err := filepath.EvalSymlinks(filepath.Join(root.path, filepath.FromSlash(name)))
	if err != nil {
		return "", err
	}
	now, err := os.Stat(canonical)
	if err != nil || !os.SameFile(actual, now) {
		return "", errors.New("子模块目录在读取时已变化")
	}
	return canonical, ctx.Err()
}

func (fs localFiles) openRegular(dir *os.Root, leaf string, st os.FileInfo) (*os.File, os.FileInfo, error) {
	// Nonblocking open prevents a regular-file -> FIFO replacement from hanging.
	var f *os.File
	var err error
	if fs.openFile != nil {
		f, err = fs.openFile(dir, leaf)
	} else {
		f, err = dir.OpenFile(leaf, os.O_RDONLY|nonblockingReadFlag, 0)
	}
	if err != nil {
		return nil, nil, err
	}

	actual, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if !actual.Mode().IsRegular() || !os.SameFile(st, actual) {
		f.Close()
		return nil, nil, errors.New("文件在读取时已变化")
	}

	return f, actual, nil
}

func (fs localFiles) ReadRange(ctx context.Context, root repositoryRoot, name string, offset int64, length int) (BlobSlice, error) {
	var out BlobSlice
	dir, leaf, err := safeLocalParent(ctx, root, name)
	if err != nil {
		return out, err
	}
	defer dir.Close()
	st, err := dir.Lstat(leaf)
	if err != nil {
		return out, err
	}
	if !st.Mode().IsRegular() {
		return out, ErrUnsupported
	}
	f, actual, err := fs.openRegular(dir, leaf, st)
	if err != nil {
		return out, err
	}
	defer f.Close()
	out.Size = actual.Size()
	if offset < 0 || offset > out.Size {
		return out, ErrOffset
	}
	out.Data = make([]byte, min(int64(length), out.Size-offset))
	if _, err = f.ReadAt(out.Data, offset); err != nil {
		return BlobSlice{}, err
	}
	return out, ctx.Err()
}
