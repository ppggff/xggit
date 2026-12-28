package catalog

func EditField(field string, v map[string]string) bool {
	return v["direction"] == "" || field == "repository" || field == "direction" || field == "projectionToken"
}
func EditChoice(field string) string {
	if field == "direction" {
		return "编辑属性"
	}
	return ""
}
func MetadataField(field string) bool { return field == "name" || field == "group" }
