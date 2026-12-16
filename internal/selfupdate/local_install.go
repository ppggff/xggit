package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// InstallTransaction synchronously prepares the backup and journal, then
// runs apply under the manager's installation and recovery guarantees.
type InstallTransaction func(apply func(context.Context) error) error

// InstallLocalRelease replaces a verified bundle on the original volume. The
// caller owns the usual installation transaction and application backup.
func InstallLocalRelease(ctx context.Context, state, target string, running Bundle, offer LocalManifest, progress func(int64, int64), transact InstallTransaction) error {
	currentOffer, err := readLocalManifest(state, running.Target, running.PublicKey)
	if err != nil {
		return err
	}
	if currentOffer != offer {
		return errors.New("本地更新清单已替换，请重新检查更新")
	}
	original, err := os.Lstat(target)
	if err != nil || !original.IsDir() {
		return errors.New("本地更新的目标应用已变化，请重新检查更新")
	}
	installed, err := ReadBundle(ctx, target)
	if err != nil {
		return err
	}
	if installed != running || CheckBuildUpgrade(installed.Build, offer.Build) != nil ||
		compareLocalVersion(offer.Version, installed.Version) < 0 ||
		offer.Identity != installed.Identifier || offer.Target != installed.Target {
		return errors.New("本地更新的目标应用已变化，请重新检查更新")
	}
	work, err := os.MkdirTemp(filepath.Dir(target), ".xggit-local-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	archivePath := filepath.Join(work, "update.zip")
	file, err := os.OpenFile(archivePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err := errors.Join(copyLocalArchive(ctx, state, offer, file, progress), file.Close()); err != nil {
		return err
	}
	unpacked := filepath.Join(work, "unpacked")
	command, canceled := bundleCommand(ctx, "/usr/bin/ditto", "-x", "-k", archivePath, unpacked)
	if out, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("无法解开本地更新包: %w: %s", bundleCommandError(ctx, err, canceled.Load()), out)
	}
	candidate := filepath.Join(unpacked, "xggit.app")
	info, err := os.Lstat(candidate)
	if err != nil || !info.IsDir() {
		return errors.New("本地更新包缺少 xggit.app")
	}
	next, err := ReadBundle(ctx, candidate)
	if err != nil {
		return err
	}
	if err = sameLocalProfile(running, next, offer); err != nil {
		return err
	}
	if err = VerifyDistributionBundle(ctx, candidate, next); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if info, err := os.Lstat(target); err != nil || !os.SameFile(original, info) {
		return errors.New("本地更新的目标应用已变化，请重新检查更新")
	}
	// Hold the verified private copy for the entire transaction. Changes in
	// the inbox can no longer affect the bytes used for installation.
	return transact(func(ctx context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if info, err := os.Lstat(target); err != nil || !os.SameFile(original, info) {
			return errors.New("本地更新的目标应用已变化，请重新检查更新")
		}
		return SwapBundles(target, candidate)
	})
}
