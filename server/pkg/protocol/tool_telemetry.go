package protocol

// ToolTelemetryV1 is compact metadata for a tool_result transcript row. Its
// presence means a daemon evaluated the result, even if Failed is unknown.
type ToolTelemetryV1 struct {
	CLI         string   `json:"cli"`
	Failed      *bool    `json:"failed,omitempty"`
	ExitCode    *int32   `json:"exit_code,omitempty"`
	FailureKind string   `json:"failure_kind,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// ToolDropReport is sent once per backend execution, including executions
// with zero discarded messages or zero tool calls. ID makes retries safe.
type ToolDropReport struct {
	ID            string `json:"id"`
	CLI           string `json:"cli"`
	BufferDropped int64  `json:"buffer_dropped"`
	UploadDropped int64  `json:"upload_dropped"`
}
