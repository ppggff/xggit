package buildinfo

import "fmt"

// Label names the running build, with its channel in the reader's language.
func Label(text func(string) string) string {
	channel := Channel
	switch channel {
	case "stable":
		channel = text("稳定版")
	case "beta":
		channel = text("测试版")
	case "test":
		channel = text("验收版")
	case "development":
		channel = text("开发版")
	}
	return fmt.Sprintf("%s %s · %s", text("构建"), Build, channel)
}
