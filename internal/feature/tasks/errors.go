package tasks

import (
	"strings"

	"xggit/internal/gitread"
)

// JobError refines generic read errors only for an actual remote worker.
func JobError(message string, remote bool, text func(string) string) string {
	if remote {
		if strings.Contains(message, gitread.ErrGitNoLazyFetch.Error()) {
			return text("远端 Git 需要支持 --no-lazy-fetch（上游 Git 2.45 或更新），请在 SSH 连接中选择兼容的 Git 程序")
		}
		if strings.Contains(message, "context deadline exceeded") {
			return text("SSH 读取超时；检查连接后重试")
		}
		if strings.Contains(message, gitread.ErrObjectUnavailable.Error()) {
			return text("远端对象不可用；补全远端对象后刷新重试，不会自动拉取")
		}
		if strings.Contains(message, gitread.ErrGitUnavailable.Error()) && !strings.Contains(message, gitread.ErrSSH.Error()) {
			return text("远端 Git 或 Python 不可用，或不支持必需的只读选项")
		}
	}
	return ErrorLabel(message, text)
}

func ErrorLabel(message string, text func(string) string) string {
	if strings.Contains(message, gitread.ErrGitNoLazyFetch.Error()) {
		return text("Git 需要支持 --no-lazy-fetch（上游 Git 2.45 或更新），请选择兼容的 Git 程序")
	}
	if strings.Contains(message, gitread.ErrSSH.Error()) {
		lower := strings.ToLower(message)
		if strings.Contains(lower, "host key verification failed") || strings.Contains(lower, "remote host identification has changed") {
			return text("SSH 主机密钥未受信任或已变化；请先在终端确认主机记录")
		}
		if strings.Contains(lower, "permission denied") {
			return text("SSH 认证失败；检查已有 SSH 配置或代理密钥")
		}
		return text("SSH 连接或远端辅助程序失败；查看详情后重试")
	}
	if strings.Contains(message, "context deadline exceeded") {
		return text("读取超时；可缩小范围后刷新重试")
	}
	if strings.Contains(message, gitread.ErrLimit.Error()) {
		return text("内容超过读取上限；可缩小范围后刷新重试")
	}
	if strings.Contains(message, gitread.ErrGitUnavailable.Error()) {
		return text("找不到 Git，或 Git 不支持必需的只读选项；安装新版 Git 后重新打开仓库")
	}
	if strings.Contains(message, gitread.ErrObjectUnavailable.Error()) {
		return text("本地对象不可用；补全本地对象后刷新重试，不会自动联网")
	}
	return message
}
