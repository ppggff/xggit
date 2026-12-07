package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"xggit/internal/automation"
	"xggit/internal/buildinfo"
	"xggit/internal/collaboration"
	"xggit/internal/filelock"
)

type connection struct {
	Instance        string `json:"instanceId"`
	Directory       string `json:"stateDirectory"`
	ClientKey       string `json:"clientKey,omitempty"`
	AuthorKey       string `json:"authorKey,omitempty"`
	AuthorConfirmed bool   `json:"authorConfirmed,omitempty"`
}

func (c connection) call(ctx context.Context, req automation.Request) (automation.Response, error) {
	req.Grant = c.ClientKey
	if c.AuthorConfirmed && req.Method != "cli.ai.register" {
		req.Author = c.AuthorKey
	}
	return automation.CallCLI(ctx, c.Directory, c.Instance, req)
}

func validKey(s string) bool {
	_, err := hex.DecodeString(s)
	return len(s) == 64 && err == nil && s == strings.ToLower(s)
}

func validContextName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func resolveContext(o options) (connection, error) {
	if o.context == "" {
		return directConnection(o)
	}
	if o.instance != "" || o.directory != "" {
		return connection{}, usageError("a named context already pins the instance and state directory")
	}
	path, err := contextPath(o.context, false)
	if err != nil {
		return connection{}, err
	}
	return loadContext(path)
}

func private(mode os.FileMode) bool { return runtime.GOOS == "windows" || mode.Perm()&0077 == 0 }

func contextPath(name string, create bool) (string, error) {
	if !validContextName(name) {
		return "", usageError("context names use lowercase letters, ASCII digits, hyphen or underscore")
	}
	directory := os.Getenv("XGGITCTL_CONTEXT_DIR")
	if directory == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		directory = filepath.Join(config, "xggitctl", "contexts")
	}
	if create {
		if err := os.MkdirAll(directory, 0700); err != nil {
			return "", err
		}
	}
	st, err := os.Lstat(directory)
	if errors.Is(err, os.ErrNotExist) {
		return "", usageError("context not found; run context add first")
	}
	if err != nil || !st.IsDir() || !private(st.Mode()) {
		return "", fmt.Errorf("context directory must be private and must not be a symlink")
	}
	return filepath.Join(directory, "context-"+name+".json"), nil
}

func directConnection(o options) (connection, error) {
	if !automation.ValidInstance(o.instance) {
		return connection{}, usageError("specify the instance UUID from Copy for AI or a named context")
	}
	directory := o.directory
	if directory == "" {
		directory = buildinfo.FixedStateDirectory
	}
	if directory == "" {
		directory = os.Getenv("XGGIT_STATE_DIR")
	}
	if directory == "" {
		directory = buildinfo.StateDirectory
	}
	if directory == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return connection{}, err
		}
		directory = filepath.Join(config, "xggit")
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return connection{}, err
	}
	if err := checkFixedDirectory(directory); err != nil {
		return connection{}, err
	}
	return connection{Directory: directory, Instance: o.instance}, nil
}

func checkFixedDirectory(directory string) error {
	if fixed := buildinfo.FixedStateDirectory; fixed != "" && filepath.Clean(directory) != filepath.Clean(fixed) {
		return &automation.Error{Code: "instance_mismatch", Message: "this QA executable is pinned to its own state directory"}
	}
	return nil
}

func loadContext(path string) (connection, error) {
	var c connection
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, usageError("context not found; run context add first")
	}
	if err != nil || !st.Mode().IsRegular() || !private(st.Mode()) || st.Size() > 4096 {
		return c, errors.New("context must be a private regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if json.Unmarshal(raw, &c) != nil || !automation.ValidInstance(c.Instance) || !filepath.IsAbs(c.Directory) ||
		!validKey(c.ClientKey) || c.AuthorKey != "" && !validKey(c.AuthorKey) || c.AuthorConfirmed && c.AuthorKey == "" {
		return connection{}, errors.New("invalid context file")
	}
	return c, checkFixedDirectory(c.Directory)
}

func lockContext(path string) (*os.File, error) {
	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := filelock.TryLock(file); err != nil {
		file.Close()
		return nil, errors.New("context is being updated by another xggitctl process")
	}
	return file, nil
}

func saveContext(path string, c connection) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".context-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(c)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil || runtime.GOOS == "windows" {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func addContext(ctx context.Context, o options, input io.Reader, diagnostic io.Writer) (json.RawMessage, error) {
	c, err := directConnection(o)
	if err != nil {
		return nil, err
	}
	path, err := contextPath(o.words[2], true)
	if err != nil {
		return nil, err
	}
	lock, err := lockContext(path)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if _, err := os.Lstat(path); err == nil {
		return nil, usageError("context already exists; use another name")
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if c.ClientKey, err = readClientKey(input, diagnostic); err != nil {
		return nil, err
	}
	if _, err := c.call(ctx, automation.Request{Method: "cli.status"}); err != nil {
		return nil, err
	}
	if err := saveContext(path, c); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"schemaVersion": 1, "status": "completed", "instanceId": c.Instance, "context": o.words[2]})
}

func authorCommand(ctx context.Context, o options) (json.RawMessage, error) {
	if o.instance != "" || o.directory != "" {
		return nil, usageError("a named context already pins the instance and state directory")
	}
	path, err := contextPath(o.context, false)
	if err != nil {
		return nil, err
	}
	lock, err := lockContext(path)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	c, err := loadContext(path)
	if err != nil {
		return nil, err
	}
	if len(o.name) > 128 {
		return nil, usageError("author name exceeds 128 bytes")
	}
	req := automation.Request{Method: "cli.ai.rename", Name: o.name}
	if o.words[1] == "register" {
		if c.AuthorKey == "" {
			if _, err := c.call(ctx, automation.Request{Method: "cli.status"}); err != nil {
				return nil, err
			}
			var key [32]byte
			if _, err := rand.Read(key[:]); err != nil {
				return nil, err
			}
			c.AuthorKey = hex.EncodeToString(key[:])
			// The server can complete registration before a response is received.
			// Save the key first so a later invocation retries with the same digest.
			if err := saveContext(path, c); err != nil {
				return nil, err
			}
		}
		req.Method = "cli.ai.register"
		req.AuthorHash = collaboration.Hash(c.AuthorKey)
	} else if !c.AuthorConfirmed {
		return nil, usageError("register the context's author first")
	}
	response, err := c.call(ctx, req)
	if err != nil {
		return nil, err
	}
	if !c.AuthorConfirmed {
		c.AuthorConfirmed = true
		if err := saveContext(path, c); err != nil {
			return nil, err
		}
	}
	return json.Marshal(map[string]any{"schemaVersion": 1, "status": "completed", "instanceId": c.Instance, "author": response.Data})
}
