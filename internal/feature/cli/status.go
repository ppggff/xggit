package cli

type Status struct {
	FeedbackEnabled     bool           `json:"feedbackEnabled"`
	FeedbackActive      bool           `json:"feedbackActive"`
	FeedbackCount       int            `json:"feedbackCount"`
	ReportVisible       bool           `json:"reportVisible"`
	UsageRecording      bool           `json:"usageRecording"`
	UsageActive         bool           `json:"usageActive"`
	UsageCount          int            `json:"usageCount"`
	MarkCount           int            `json:"markCount"`
	ContentRead         bool           `json:"contentRead"`
	ContextLimits       map[string]int `json:"contextLimits"`
	ResultNotifications string         `json:"resultNotifications"`
	Enabled             bool           `json:"enabled"`
	Running             bool           `json:"running"`
	ReadOnly            bool           `json:"readOnly"`
	Error               string         `json:"error,omitempty"`
	InstanceID          string         `json:"instanceId,omitempty"`
	RunID               string         `json:"runId,omitempty"`
	Protocol            int            `json:"protocol"`
	CLIPath             string         `json:"cliPath,omitempty"`
	StateDirectory      string         `json:"stateDirectory"`
}
