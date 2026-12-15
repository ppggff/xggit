package agentguide

import (
	"os"
	"runtime"
	"strings"
)

func FeedbackNote(locale string) string {
	if locale == "en" {
		return "\nFor missing, confusing, unexpected or cumbersome CLI behavior, follow the guide to send local feedback. Prioritize the task and skip uneventful runs."
	}
	return "\n遇到 xggitctl 功能缺失、难以理解、结果异常或操作繁琐时，请按指南提交本机反馈。优先完成任务，无需逐次评价。"
}

// The desktop name helps identify the right machine. It is never an SSH alias.
func Prompt(command, locale string) string {
	host, _ := os.Hostname()
	return handoff(command, host, locale, runtime.GOOS == "windows")
}

func handoff(command, host, locale string, windows bool) string {
	lang := "zh"
	if locale == "en" {
		lang = "en"
	}
	text := func(zh, en string) string {
		if lang == "en" {
			return en
		}
		return zh
	}
	var b strings.Builder
	b.WriteString(text("请用 xggitctl 和我一起审查代码。以运行 xggit 的用户身份在桌面主机上执行。", "Review code with me using xggitctl. Run this on the xggit desktop as the user running the app."))
	if host != "" && len(host) <= 255 && strings.Trim(host, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-_") == "" {
		b.WriteString(text("主机名仅供核对（", " Hostname for reference (") + host + text("）。", ")."))
	}
	b.WriteString(text("SSH 目标不明时先问我，勿从仓库地址推断。", " Ask me if the SSH destination is unclear. Never infer it from a Git URL."))
	if windows {
		b.WriteString(text("\n在本机或已登录的 PowerShell 中执行。", "\nUse PowerShell locally or in an existing SSH session."))
		b.WriteString("\n\nfunction xggit_review { " + command + " @args }\nxggit_review guide --lang " + lang + "\nif ($LASTEXITCODE -eq 0) { xggit_review status --brief --json }\nif ($LASTEXITCODE -eq 0) { xggit_review ui state --json }\n")
	} else {
		delimiter := "XGGIT"
		for strings.Contains(command, "\n"+delimiter+"\n") {
			delimiter += "_"
		}
		remote := "ssh -T -- \"${XGGIT_SSH:?}\" sh -s <<'" + delimiter + "'"
		b.WriteString(text("\n本机或已登录时直接执行。远程调用时，将 XGGIT_SSH 设为已确认的登录目标，仅将脚本首行换为 ", "\nRun as written locally or if already logged in. For remote use, set XGGIT_SSH to the confirmed destination and replace only the first line with ") + remote)
		b.WriteString("\n\nsh -s <<'" + delimiter + "'\nxggit_review() {\n  " + command + " \"$@\"\n}\nxggit_review guide --lang " + lang + " &&\nxggit_review status --brief --json &&\nxggit_review ui state --json\n" + delimiter + "\n")
	}
	b.WriteString(text("\n后续复用同一主机、命令路径和实例参数。连接失败就停下。先只读，按要求展示或标记，明确授权后再发表讨论或改设置。", "\nKeep the same host, executable and instance options. Stop on connection failure. Read first. Navigate or mark only on request. Get explicit approval before posting or changing settings."))
	return b.String()
}
