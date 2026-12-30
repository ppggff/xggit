package sidebar

func SuggestGroups(s State, remotes []string, add func(string)) {
	for _, group := range NewReport(s, remotes).Groups {
		add(group.ID)
	}
}
func SuggestOrders(id string, add func(string)) {
	group := GroupName(id)
	if group == "" {
		for _, choice := range baseOrders() {
			add(OrderID(choice))
		}
		return
	}
	for _, choice := range Choices(group) {
		add(OrderID(choice))
	}
}
func SuggestModes(add func(...string)) {
	choices := modes()
	ids := make([]string, len(choices))
	for i, choice := range choices {
		ids[i] = choice.id
	}
	add(ids...)
}
func SuggestFolders(rows []Row, add func(string)) {
	for _, row := range rows {
		if row.Header || row.Folder {
			add(RowKey(row))
		}
	}
}
