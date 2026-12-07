package gitread

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/pkg/sftp"
)

// Each operation owns its subsystem channel. OpenSSH still multiplexes the
// encrypted connection; canceling this channel never closes a peer's client.
func (f *nativeFiles) sftpQuery(ctx context.Context, root repositoryRoot, op, name string, limit int) (output []byte, resultErr error) {
	return f.sftpQueryChannel(ctx, root, op, name, limit, false)
}
func (f *nativeFiles) sftpQueryChannel(ctx context.Context, root repositoryRoot, op, name string, limit int, fresh bool) (output []byte, resultErr error) {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	subsystem := f.cfg.sftpSubsystem
	if subsystem == "" {
		subsystem = "sftp"
	}
	cmd := sshChannelCommandOptions(child, f.cfg, subsystem, true, fresh)
	cmd.sshContext = nil // SFTP owns the unframed request/response streams.
	trace := traceCommand(ctx, root.location, "sftp-"+op, cmd)
	traceFinished := false
	defer func() {
		if !traceFinished {
			trace.done(resultErr)
		}
	}()
	request, _ := json.Marshal(struct{ Operation, Root, Path string }{op, root.path, name})
	trace.input.Write(request)
	stderr := &capped{limit: 64 << 10}
	cmd.Stderr = io.MultiWriter(&trace.stderr, cancelLimitWriter{stderr, cancel})
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	defer input.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	defer stdout.Close()
	if err := cmd.Start(); err != nil {
		return nil, nativeFileError(ctx, f.cfg, fmt.Errorf("%w: %w", ErrSSH, err))
	}
	client, handshakeErr := sftp.NewClientPipe(stdout, input, sftp.UseConcurrentReads(true), sftp.MaxConcurrentRequestsPerFile(8), sftp.UseFstat(true))
	if handshakeErr == nil {
		f.observe("sftp", "")
		output, resultErr = sftpFileOperation(client, root, op, name, limit)
		if err := client.Close(); resultErr == nil && err != nil {
			resultErr = err
		}
	} else {
		resultErr = handshakeErr
	}
	input.Close()
	stdout.Close()
	waitErr := cmd.Wait() // join stderr copying before inspecting it or finishing trace
	if ctx.Err() != nil || f.cfg.transport != nil && f.cfg.transport.closed.Load() {
		return nil, nativeFileError(ctx, f.cfg, resultErr)
	}
	if stderr.hitLimit {
		return nil, ErrLimit
	}
	if handshakeErr != nil {
		if sftpUnavailableMessage(stderr.String()) || unsupportedSFTPVersion(handshakeErr) {
			return nil, errSFTPUnavailable
		}
		// A ControlMaster may consume the subsystem rejection diagnostic. An
		// isolated, strict SSH retry can establish the actual cause, rather than
		// treating a generic EOF/255 as permission to downgrade. Healthy traffic
		// keeps using the shared master; file-operation errors never reach here.
		if !fresh && f.cfg.control != "" && stderr.String() == "" && (errors.Is(handshakeErr, io.EOF) || errors.Is(handshakeErr, io.ErrUnexpectedEOF)) {
			trace.done(fmt.Errorf("%w: multiplexed SFTP handshake: %w", ErrSSH, handshakeErr))
			traceFinished = true
			return f.sftpQueryChannel(ctx, root, op, name, limit, true)
		}
		return nil, fmt.Errorf("%w: SFTP: %v (channel: %v): %s", ErrSSH, handshakeErr, waitErr, strings.TrimSpace(stderr.String()))
	}
	if resultErr == nil && waitErr != nil {
		resultErr = fmt.Errorf("%w: SFTP channel: %w", ErrSSH, waitErr)
	}
	if resultErr != nil {
		return nil, sftpFileError(resultErr)
	}
	trace.output.Write(output)
	return output, nil
}

type cancelLimitWriter struct {
	io.Writer
	cancel func()
}

func (w cancelLimitWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if errors.Is(err, ErrLimit) {
		w.cancel()
	}
	return n, err
}
func sftpFileError(err error) error {
	var status *sftp.StatusError
	if errors.As(err, &status) {
		switch status.Code {
		case 2:
			return os.ErrNotExist
		case 3:
			return os.ErrPermission
		case 6, 7:
			return fmt.Errorf("%w: %w", ErrSSH, err)
		}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %w", ErrSSH, err)
	}
	return err
}

func unsupportedSFTPVersion(err error) bool {
	// The pinned client exposes this negotiation error only as an internal type.
	// Match its own exact diagnostic, never a filename/status/error from a read.
	const prefix = "sftp: unexpected server version: want 3, got "
	_, suffix, ok := strings.Cut(err.Error(), prefix)
	return ok && suffix != "" && strings.Trim(suffix, "0123456789") == ""
}
func sftpFileOperation(c *sftp.Client, root repositoryRoot, op, name string, limit int) ([]byte, error) {
	canonical, err := c.RealPath(root.path)
	if err != nil {
		return nil, err
	}
	if !path.IsAbs(canonical) {
		return nil, errors.New("无效远端文件根")
	}
	current := canonical
	parts := strings.Split(name, "/")
	for _, part := range parts[:len(parts)-1] {
		current = path.Join(current, part)
		st, err := c.Lstat(current)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("仓库路径不允许目录符号链接")
		}
	}
	filePath := path.Join(current, parts[len(parts)-1])
	st, err := c.Lstat(filePath)
	if err != nil {
		return nil, err
	}
	if op == "submodule" {
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("子模块路径不是工作区内的目录")
		}
		if _, err := c.Lstat(path.Join(filePath, ".git")); err != nil {
			return nil, err
		}
		// Repo locations have already been canonicalized by Git. Returning the
		// authorized lexical root also preserves a caller's alias in private tests.
		return []byte(path.Join(root.path, name)), nil
	}
	if st.Mode()&os.ModeSymlink != 0 {
		if root.purpose == commonRoot {
			return nil, errors.New("仓库元数据不是普通文件")
		}
		target, err := c.ReadLink(filePath)
		if err != nil {
			return nil, err
		}
		if op == "size" {
			return []byte(strconv.Itoa(len(target))), nil
		}
		if len(target) > limit {
			return nil, &fileReadSizeLimit{int64(len(target))}
		}
		return []byte(target), nil
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("不是普通文件")
	}
	if op == "size" {
		return []byte(strconv.FormatInt(st.Size(), 10)), nil
	}
	if st.Size() < 0 {
		return nil, errors.New("无效文件大小")
	}
	if st.Size() > int64(limit) {
		return nil, &fileReadSizeLimit{st.Size()}
	}
	file, err := c.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !actual.Mode().IsRegular() || actual.Size() != st.Size() || !actual.ModTime().Equal(st.ModTime()) {
		return nil, errors.New("文件在读取时已变化")
	}
	// WriteTo uses the library's bounded packet pipeline. ReadAll/Read loop
	// bypasses that path and serializes every 32KiB packet on high latency SSH.
	out := &capped{limit: limit}
	if _, err := file.WriteTo(out); err != nil {
		return nil, err
	}
	data := out.Bytes()
	after, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if after.Size() != actual.Size() || int64(len(data)) != actual.Size() || !after.ModTime().Equal(actual.ModTime()) {
		return nil, errors.New("文件在读取时已变化")
	}
	return data, nil
}
