package selfupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

const (
	LocalUpdateDirectory = "local-updates"
	localManifestLimit   = 512 << 10
	localNotesLimit      = 64 << 10
	localArchiveLimit    = 1 << 30
)

// LocalRelease is signed together with the hash of its exact installation ZIP.
type LocalRelease struct {
	Schema   int    `json:"schema"`
	Identity string `json:"identity"`
	Target   string `json:"target"`
	Version  string `json:"version"`
	Build    string `json:"build"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	Notes    string `json:"notes,omitempty"`
}

type LocalManifest struct {
	LocalRelease
	Signature string `json:"signature"`
}

func LocalManifestName(target string) string { return "update-" + target + ".json" }

func (r LocalRelease) ArchiveName() string {
	return "xggit-" + r.Version + "-" + r.Build + "-" + r.Target + ".zip"
}

func (r LocalRelease) validate() error {
	build, buildErr := strconv.ParseUint(r.Build, 10, 64)
	hash, hashErr := hex.DecodeString(r.SHA256)
	if r.Schema != 1 || r.Identity == "" || (r.Target != "darwin-arm64" && r.Target != "darwin-amd64") ||
		!ValidVersion(r.Version) || buildErr != nil || build == 0 || strconv.FormatUint(build, 10) != r.Build ||
		r.Size <= 0 || r.Size > localArchiveLimit || hashErr != nil || len(hash) != sha256.Size ||
		len(r.Notes) > localNotesLimit {
		return errors.New("本地更新清单无效")
	}
	return nil
}

func SignLocalRelease(r LocalRelease, key ed25519.PrivateKey) (LocalManifest, error) {
	if err := r.validate(); err != nil {
		return LocalManifest{}, err
	}
	if len(key) != ed25519.PrivateKeySize {
		return LocalManifest{}, errors.New("invalid Ed25519 private key")
	}
	payload, err := json.Marshal(r)
	if err != nil {
		return LocalManifest{}, err
	}
	return LocalManifest{r, base64.StdEncoding.EncodeToString(ed25519.Sign(key, payload))}, nil
}

func readLocalManifest(state, target, publicKey string) (LocalManifest, error) {
	root, err := openLocalInbox(state)
	if err != nil {
		return LocalManifest{}, err
	}
	defer root.Close()
	file, err := openLocalRegular(root, LocalManifestName(target))
	if err != nil {
		return LocalManifest{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, localManifestLimit+1))
	if err != nil {
		return LocalManifest{}, err
	}
	var manifest LocalManifest
	if len(data) > localManifestLimit || json.Unmarshal(data, &manifest) != nil {
		return LocalManifest{}, errors.New("本地更新清单无效")
	}
	if err := manifest.validate(); err != nil {
		return LocalManifest{}, err
	}
	key, keyErr := base64.StdEncoding.DecodeString(publicKey)
	signature, sigErr := base64.StdEncoding.DecodeString(manifest.Signature)
	payload, err := json.Marshal(manifest.LocalRelease)
	if err != nil || keyErr != nil || len(key) != ed25519.PublicKeySize || sigErr != nil ||
		!ed25519.Verify(ed25519.PublicKey(key), payload, signature) {
		return LocalManifest{}, errors.New("本地更新清单的签名无效")
	}
	return manifest, nil
}

func CheckLocalRelease(ctx context.Context, state string, running Bundle) (*LocalManifest, error) {
	manifest, err := readLocalManifest(state, running.Target, running.PublicKey)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if manifest.Target != running.Target || manifest.Identity != running.Identifier {
		return nil, errors.New("本地更新与此应用或架构不匹配")
	}
	if CheckBuildUpgrade(running.Build, manifest.Build) != nil || compareLocalVersion(manifest.Version, running.Version) < 0 {
		return nil, nil
	}
	if err = copyLocalArchive(ctx, state, manifest, io.Discard, nil); err != nil {
		return nil, err
	}
	return &manifest, nil
}

func openLocalRegular(root *os.Root, name string) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("本地更新目录只接受普通文件")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	if opened, err := file.Stat(); err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		_ = file.Close()
		return nil, errors.New("本地更新文件已变化")
	}
	return file, nil
}

func openLocalInbox(state string) (*os.Root, error) {
	root, err := os.OpenRoot(state)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(LocalUpdateDirectory)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("本地更新入口必须是普通目录")
	}
	return root.OpenRoot(LocalUpdateDirectory)
}

func copyLocalArchive(ctx context.Context, state string, offer LocalManifest, dst io.Writer, progress func(int64, int64)) error {
	root, err := openLocalInbox(state)
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := openLocalRegular(root, offer.ArchiveName())
	if err != nil {
		return err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || info.Size() != offer.Size {
		return errors.New("本地更新包的大小与清单不符")
	}
	hash := sha256.New()
	writer := io.MultiWriter(dst, hash)
	left := offer.Size
	buffer := make([]byte, 128<<10)
	for left > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		size, err := io.ReadFull(file, buffer[:min(left, int64(len(buffer)))])
		if err != nil {
			return err
		}
		if _, err = writer.Write(buffer[:size]); err != nil {
			return err
		}
		left -= int64(size)
		if progress != nil {
			progress(offer.Size-left, offer.Size)
		}
	}
	if _, err := file.Read(buffer[:1]); err != io.EOF || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), offer.SHA256) {
		return errors.New("本地更新包的摘要与签名清单不符")
	}
	return ctx.Err()
}

func compareLocalVersion(a, b string) int {
	baseA, preA, _ := strings.Cut(a, "-")
	baseB, preB, _ := strings.Cut(b, "-")
	if order := compareVersionFields(baseA, baseB); order != 0 || preA == preB {
		return order
	}
	if preA == "" {
		return 1
	}
	if preB == "" {
		return -1
	}
	return compareVersionFields(preA, preB)
}

func compareVersionFields(a, b string) int {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(left), len(right)) {
		x, y := left[i], right[i]
		xNumeric := strings.Trim(x, "0123456789") == ""
		yNumeric := strings.Trim(y, "0123456789") == ""
		switch {
		case xNumeric && yNumeric:
			x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
			if len(x) != len(y) {
				return len(x) - len(y)
			}
		case xNumeric:
			return -1
		case yNumeric:
			return 1
		}
		if order := strings.Compare(x, y); order != 0 {
			return order
		}
	}
	return len(left) - len(right)
}

func sameLocalProfile(old, next Bundle, offer LocalManifest) error {
	want := old
	want.Version, want.Build = offer.Version, offer.Build
	if next != want {
		return errors.New("本地更新包与签名清单或已安装的更新配置不匹配")
	}
	return nil
}
