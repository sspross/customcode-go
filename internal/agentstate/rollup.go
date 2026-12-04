package agentstate

var urgency = map[Shown]int{
	Idle:    1,
	Working: 2,
	Blocked: 3,
}

func RollUp(terminals []Shown) Shown {
	project := None
	for _, terminal := range terminals {
		if urgency[terminal] > urgency[project] {
			project = terminal
		}
	}
	return project
}
