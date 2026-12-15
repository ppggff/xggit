package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"xggit/internal/automation"
)

func feedbackHelp(lang string) string {
	syntax := `xggitctl feedback send missing|confusing|unexpected|inefficient|unclear
  --problem TEXT [--intent TEXT] [--expected TEXT] [--outcome completed|workaround|blocked]
  [--call ID] [--command NAME] [--json]
`
	if lang == "zh" {
		return syntax + `仅在 status 的 feedback.enabled 为 true 时使用。只保存在应用内存，不改动仓库、视图、设置或讨论。遵守用户的禁写要求。遇到缺失、困惑、异常、繁琐或说明不清时，先处理任务，再为每个不同问题提交一次本机反馈。普通仓库问题、偶然拼错或顺利完成无需反馈。
用简短的单行概述，每项最多 240 个字符。禁止路径、仓库名、代码、完整命令、原始输出及敏感信息。--command 仅填已有命令名称。可用返回的 callId 关联调用。失败不影响任务。不能读取或清空报告。
示例  xggitctl feedback send missing --intent '按作者筛选' --problem '没有找到相应筛选项' --outcome workaround
`
	}
	return syntax + `Only when status shows feedback.enabled=true. Saved in app memory only. No repository, view, settings or discussion changes. Respect explicit restrictions on writes. Finish the task first. Send one local report per distinct CLI gap, confusion, unexpected behavior, inefficient workflow or unclear instruction. Skip routine repository issues, isolated typos and smooth runs.
Use single-line summaries up to 240 characters each. Exclude paths, repository names, code, full commands, raw output and secrets. Use an existing command name only for --command. Link a returned callId with --call if available. Continue if reporting fails. The CLI cannot read or clear reports.
Example  xggitctl feedback send missing --intent 'Filter by author' --problem 'Could not find an author filter' --outcome workaround
`
}

func runFeedback(ctx context.Context, args []string, out, diag io.Writer) int {
	asJSON := slices.Contains(args, "--json")
	fail := func(err error) int { return reportError(diag, asJSON, err, nil) }
	var f automation.Feedback
	var o options
	var words []string
	lang := ""
	fields := map[string]*string{"--state-dir": &o.directory, "--instance": &o.instance, "--lang": &lang, "--call": &f.CallID, "--command": &f.Command, "--intent": &f.Intent, "--expected": &f.Expected, "--problem": &f.Problem, "--outcome": &f.Outcome}
	help := false
	for i := 0; i < len(args); i++ {
		k := args[i]
		switch k {
		case "--json":
			continue
		case "--help", "-h":
			help = true
			continue
		}
		if !strings.HasPrefix(k, "-") {
			words = append(words, k)
			continue
		}
		dest := fields[k]
		i++
		if dest == nil || *dest != "" || i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
			return fail(usageError("invalid feedback option; see feedback --help"))
		}
		*dest = args[i]
	}
	if lang == "" {
		lang = cliLanguage()
	} else if lang != "zh" && lang != "en" {
		return fail(usageError("expected --lang zh or en"))
	}
	if help || slices.Equal(words, []string{"feedback", "help"}) || slices.Equal(words, []string{"feedback"}) {
		fmt.Fprint(out, feedbackHelp(lang))
		return 0
	}
	if len(words) != 3 || words[0] != "feedback" || words[1] != "send" {
		return fail(usageError("use feedback send TYPE --problem TEXT"))
	}
	f.Kind = words[2]
	if err := f.Validate(); err != nil {
		return fail(err)
	}
	conn, err := directConnection(o)
	if err != nil {
		return fail(err)
	}
	resp, err := automation.SendFeedback(ctx, conn.Directory, conn.Instance, f)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintln(out, string(resp.Data))
	return 0
}

func withCallID(data json.RawMessage, diag io.Writer) json.RawMessage {
	u, ok := diag.(*usageDiagnostic)
	if !ok || u.event.CallID == "" || len(data) < 2 || data[0] != '{' {
		return data
	}
	prefix := fmt.Sprintf(`{"callId":"%s"`, u.event.CallID)
	if len(data) > 2 {
		prefix += ","
	}
	return append([]byte(prefix), data[1:]...)
}
