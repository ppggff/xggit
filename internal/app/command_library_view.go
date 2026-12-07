package app

func commandKindLabel(kind string) string {
	if kind == "query" {
		return "查询"
	}
	if kind == "action" {
		return "动作"
	}
	if kind == "preset" {
		return "预设"
	}
	if kind == "composite" {
		return "组合"
	}
	return "全部"
}
