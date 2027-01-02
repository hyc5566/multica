package agent

import (
	"math"
	"strings"
)

// ToolOutcome carries provider evidence only. A nil Failed means the provider
// did not report an outcome. FailureKind contains normalized protocol values.
type ToolOutcome struct {
	Failed      *bool
	ExitCode    *int32
	FailureKind string
}

func toolOutcomeFromStatus(status string, exitCode *int32) ToolOutcome {
	outcome := ToolOutcome{ExitCode: exitCode}
	failed := false
	switch strings.ToLower(status) {
	case "declined":
		failed, outcome.FailureKind = true, "declined"
	case "failed", "error":
		failed, outcome.FailureKind = true, "failed"
	case "completed", "done":
	default:
		if exitCode == nil {
			return outcome
		}
	}
	if exitCode != nil && *exitCode != 0 {
		failed = true
		if outcome.FailureKind != "declined" {
			outcome.FailureKind = "nonzero_exit"
		}
	}
	outcome.Failed = &failed
	return outcome
}

func toolExitCode(value any) *int32 {
	// Codex notification maps are decoded by encoding/json with float64 numbers.
	number, ok := value.(float64)
	if !ok || number < math.MinInt32 || number > math.MaxInt32 || math.Trunc(number) != number {
		return nil
	}
	code := int32(number)
	return &code
}
