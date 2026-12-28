package body

func ZoomField(field string, v map[string]string) bool {
	return field != "value" || v["direction"] == "set"
}
