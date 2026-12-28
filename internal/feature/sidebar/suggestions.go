package sidebar

func SuggestGroups(s State, remotes []string, add func(string)) {
	for _, group := range NewReport(s, remotes).Groups {
		add(group.ID)
	}
}
func SuggestOrders(id string, add func(string)) {
	group := GroupName(id)
	if group == "" {
		add("name")
		add("recent")
		return
	}
	for _, choice := range Choices(group) {
		add(OrderID(choice))
	}
}
func SuggestModes(add func(...string)) { add("all", "references", "hidden") }
func SuggestFolders(rows []Row, add func(string)) {
	for _, row := range rows {
		if row.Header || row.Folder {
			add(RowKey(row))
		}
	}
}
