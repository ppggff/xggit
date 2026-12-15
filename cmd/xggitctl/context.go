package main

import (
	"context"
	"os"
	"path/filepath"
	"xggit/internal/automation"
	"xggit/internal/buildinfo"
)

type connection struct{ Directory, Instance string }

func (c connection) call(ctx context.Context, req automation.Request) (automation.Response, error) {
	req.Local = true
	return automation.CallCLI(ctx, c.Directory, c.Instance, req)
}

func cliDirectory(o options) (string, error) {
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
			return "", err
		}
		directory = filepath.Join(config, "xggit")
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	return directory, checkFixedDirectory(directory)
}
func directConnection(o options) (connection, error) {
	directory, err := cliDirectory(o)
	if err != nil {
		return connection{}, err
	}
	if o.instance == "" {
		d, err := automation.ReadDiscoveryFile(automation.DiscoveryPath(directory))
		if err != nil {
			return connection{}, &automation.Error{Code: "app_unavailable", Message: "start xggit and enable Settings → Command Line & Automation"}
		}
		o.instance = d.Instance
	}
	if !automation.ValidInstance(o.instance) {
		return connection{}, usageError("invalid instance UUID")
	}
	return connection{Directory: directory, Instance: o.instance}, nil
}

func checkFixedDirectory(directory string) error {
	if fixed := buildinfo.FixedStateDirectory; fixed != "" && filepath.Clean(directory) != filepath.Clean(fixed) {
		return &automation.Error{Code: "instance_mismatch", Message: "this QA executable is pinned to its own state directory"}
	}
	return nil
}
