package tasks

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
)

func TestJobErrorsRespectEndpointAndOriginalDiagnostic(t *testing.T) {
	text := func(s string) string { return "!" + s }
	for _, tc := range []struct {
		raw    string
		remote bool
		want   string
	}{
		{gitread.ErrGitNoLazyFetch.Error(), false, "Git 需要支持"}, {gitread.ErrGitNoLazyFetch.Error(), true, "远端 Git 需要支持"},
		{"context deadline exceeded", true, "SSH 读取超时"}, {"context deadline exceeded", false, "读取超时"},
		{gitread.ErrObjectUnavailable.Error(), false, "本地对象不可用"}, {gitread.ErrObjectUnavailable.Error(), true, "远端对象不可用"},
		{gitread.ErrGitUnavailable.Error(), true, "远端 Git 或 Python"}, {gitread.ErrGitUnavailable.Error(), false, "找不到 Git"},
		{gitread.ErrSSH.Error() + " Host key verification failed", true, "SSH 主机密钥"},
		{gitread.ErrSSH.Error() + " PERMISSION DENIED " + gitread.ErrGitUnavailable.Error(), true, "SSH 认证失败"},
		{gitread.ErrSSH.Error(), false, "SSH 连接"}, {gitread.ErrLimit.Error(), false, "内容超过"},
	} {
		if got := JobError(tc.raw, tc.remote, text); !strings.HasPrefix(got, "!"+tc.want) {
			t.Errorf("got %q for %q", got, tc.raw)
		}
	}
	if got := JobError("original", true, text); got != "original" {
		t.Fatal(got)
	}
}
