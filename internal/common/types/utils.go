package types

var JobState = map[State]string{
	Pending:    "排队中",
	Starting:   "启动中",
	Running:    "运行中",
	Succeed:    "成功",
	Cancelled:  "停止",
	Failed:     "失败",
	Scheduling: "调度中",
}

// GetJobStateName returns state-name for state
func GetJobStateName(s State) string {
	return JobState[s]
}
