package palette

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandview"
)

type ReaderDisplay struct {
	Scope, Repository, Page, Source, Side string
	FocusToken, FocusKind                 string
	FocusSerial                           uint64
	Family                                string
	Size                                  float32
}

func PanelToken(run, form, result, source, context string, session uint64) string {
	return cmdkernel.Key(struct {
		Run, Form, Result, Source, Context string
		Session                            uint64
	}{run, form, result, source, context, session})
}
func (args ReaderDisplay) FieldKey(kind string) string {
	return cmdexec.ReaderFieldKey(args.Scope, args.Repository, args.Page, args.Source, args.Side, kind)
}

func (d ReaderDisplay) Describe(body commandview.Body, t func(string) string) commandview.Body {
	body.ReadOnly = d.Scope == "command-output"
	body.Source = d.Source
	body.Label = t("命令结果 JSON")
	body.FontFamily, body.FontSize = "monospace", 11
	body.FindKey, body.GoToKey = d.FieldKey("find"), d.FieldKey("goto")
	if d.FocusToken == body.Identity {
		body.FocusKind, body.FocusSerial = d.FocusKind, d.FocusSerial
	}
	if !body.ReadOnly {
		body.Label = t("命令定义 JSON")
		body.FontFamily, body.FontSize = d.Family, d.Size
	}
	return body
}

func IconNames() []string {
	return []string{"toc", "copy", "close", "plus", "search", "code", "collapse", "expand", "run", "up", "down"}
}
func Labels(t func(string) string) map[string]string {
	labels := map[string]string{}
	for _, key := range []string{"定位", "新建", "插入模板", "插入", "当前草稿", "当前命令不在筛选结果中", "命令与状态", "命令库", "查询 UI 状态", "复制命令结果", "关闭", "选择命令", "选择", "执行命令", "取消组合运行", "显示完整结果", "收起结果", "新建用户命令", "关闭命令库", "搜索命令名称或 ID…", "搜索命令", "清除命令搜索", "命令类型", "命令来源", "没有匹配的命令", "所选命令已不可用", "插入到当前定义", "复制为用户预设", "恢复定义", "编辑", "复制定义", "归档定义", "打开参数表单", "在定义中查找", "格式化 JSON", "折叠定义", "展开定义", "插入命令模板", "保存定义", "丢弃草稿", "运行已保存定义", "正则无效", "正则无效 · 缺少 ]", "没有匹配", "查找文本", "关闭文件内查找", "区分大小写", "全词匹配", "正则表达式", "仅选中范围", "上一个匹配", "下一个匹配", "当前 %d 行 · %d 列   共 %d 行", "请输入有效位置（1–%d 行）", "跳转到行", "关闭文件跳行"} {
		labels[key] = t(key)
	}
	return labels
}
