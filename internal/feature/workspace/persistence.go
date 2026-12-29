package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"xggit/internal/durablefile"
)

const Version = 2

func Directory(settings string) string { return filepath.Join(filepath.Dir(settings), "workspace") }

// The store owns serialization, locking and the paired commit journal.
// No save, decode or translation capability is retained after opening.
type RecoveryStore interface {
	HasPairedSnapshot() bool
	RecoverPairedSnapshot(data, settings []byte) ([]byte, bool, error)
	Save(data []byte) error
	ClearPairedSnapshot() error
}
type Recovery struct {
	Present       bool
	Legacy        []byte
	ValidatedSize int
	Warning       string
}

func Recover(st RecoveryStore, path string, data []byte, decode func([]byte) (int, error), tr func(string) string) (Recovery, error) {
	settings, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Recovery{}, fmt.Errorf("配对快照设置无法读取：%w", err)
	}
	if st.HasPairedSnapshot() {
		if err = durablefile.SyncDir(filepath.Dir(path)); err != nil {
			return Recovery{}, fmt.Errorf("配对快照设置无法确认落盘：%w", err)
		}
	}
	data, pending, err := st.RecoverPairedSnapshot(data, settings)
	if err != nil {
		return Recovery{}, fmt.Errorf("配对快照无法安装：%w", err)
	}
	if len(data) == 0 {
		return Recovery{}, nil
	}
	version, err := decode(data)
	if err != nil || version != Version && version != 1 {
		return Recovery{}, errors.New(tr("会话状态版本不支持或文件损坏，原文件已保留"))
	}
	result := Recovery{Present: true}
	if pending {
		if err := st.Save(data); err != nil {
			result.Warning = "配对快照已恢复，保存仍失败：" + err.Error()
		} else if err := st.ClearPairedSnapshot(); err != nil {
			result.Warning = "配对快照清理失败：" + err.Error()
		}
	}
	if version == 1 {
		result.Legacy = append([]byte(nil), data...)
	} else {
		result.ValidatedSize = len(data)
	}
	return result, nil
}

// A successful save stays durable even when cleanup fails. The caller
// must record that outcome without erasing the cleanup error.
func SaveNow(st RecoveryStore, data []byte) (bool, error) {
	if err := st.Save(data); err != nil {
		return false, err
	}
	return true, st.ClearPairedSnapshot()
}
func MaySave(blocked, available bool) error {
	if blocked || !available {
		return errors.New("会话状态存储不可用，当前窗口已保留")
	}
	return nil
}
func LatestResult(reported, latest error) bool {
	return reported == nil && latest == nil || reported != nil && latest != nil && latest.Error() == reported.Error()
}
func SaveMessage(err error, previous string, tr func(string) string) (string, bool) {
	message := ""
	if err != nil {
		message = tr("保存会话失败：") + err.Error()
	}
	return message, message != previous
}
func CheckpointDelay(window, closing, available, scheduled bool) time.Duration {
	if !window || closing || !available || scheduled {
		return 0
	}
	return time.Second
}

// OwnsSessions is true only when the separate workspace has a durable
// snapshot. Blocked recovery must never remove the settings file's mirror.
func OwnsSessions(blocked, persisted bool, written func() bool) bool {
	return !blocked && (persisted || written())
}
