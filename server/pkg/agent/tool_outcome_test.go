package agent

import (
	"encoding/json"
	"fmt"
	"testing"
)

func assertToolOutcome(t *testing.T, msg Message, failed *bool, code *int32, kind string) {
	t.Helper()
	got := msg.ToolOutcome
	if msg.Type != MessageToolResult ||
		(got.Failed == nil) != (failed == nil) || (failed != nil && *got.Failed != *failed) ||
		(got.ExitCode == nil) != (code == nil) || (code != nil && *got.ExitCode != *code) ||
		got.FailureKind != kind {
		t.Errorf("tool outcome = %+v, want failed=%v exit=%v kind=%q", got, failed, code, kind)
	}
}

func TestClaudeToolOutcome(t *testing.T) {
	passed, failed := false, true
	for _, tc := range []struct {
		flag string
		want *bool
		kind string
	}{{`,"is_error":false`, &passed, ""}, {`,"is_error":true`, &failed, "failed"}, {"", nil, ""}} {
		var got Message
		(&claudeBackend{}).handleUserWithSender(claudeSDKMessage{Message: json.RawMessage(
			`{"content":[{"type":"tool_result","tool_use_id":"c","content":"fixture"` + tc.flag + `}]}`,
		)}, func(message Message) { got = message })
		assertToolOutcome(t, got, tc.want, nil, tc.kind)
	}
}

func TestClaudeTranscriptBufferCountsDiscardedMessages(t *testing.T) {
	ch := make(chan Message, 256)
	sender := newClaudeStreamCoalescer(ch, nil)
	for range cap(ch) {
		sender.send(Message{Type: MessageToolUse})
	}
	(&claudeBackend{}).handleUserWithSender(claudeSDKMessage{Message: json.RawMessage(
		`{"content":[{"type":"tool_result","tool_use_id":"lost","is_error":true}]}`,
	)}, sender.send)
	if got := sender.dropped.Load(); got != 1 || len(ch) != cap(ch) {
		t.Fatalf("drops=%d, buffered=%d", got, len(ch))
	}
	<-ch
	sender.send(Message{Type: MessageText})
	if got := sender.dropped.Load(); got != 1 {
		t.Fatalf("successful send changed discard count to %d", got)
	}
}

func TestCodexToolOutcome(t *testing.T) {
	passed, failed := false, true
	zero, seven := int32(0), int32(7)
	for _, tc := range []struct {
		name, itemType, status string
		exit                   *int32
		want                   *bool
		kind                   string
	}{
		{"command success", "commandExecution", "completed", &zero, &passed, ""},
		{"nonzero without output", "commandExecution", "failed", &seven, &failed, "nonzero_exit"},
		{"missing command signals", "commandExecution", "", nil, nil, ""},
		{"command declined", "commandExecution", "declined", nil, &failed, "declined"},
		{"change succeeded", "fileChange", "completed", nil, &passed, ""},
		{"change failed", "fileChange", "failed", nil, &failed, "failed"},
		{"change unknown", "fileChange", "", nil, nil, ""},
		{"MCP succeeded", "mcpToolCall", "completed", nil, &passed, ""},
		{"MCP failed", "mcpToolCall", "failed", nil, &failed, "failed"},
		{"MCP unknown", "mcpToolCall", "", nil, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got Message
			client := &codexClient{onMessage: func(message Message) { got = message }}
			item := map[string]any{"type": tc.itemType, "id": "tool_1"}
			if tc.status != "" {
				item["status"] = tc.status
			}
			if tc.exit != nil {
				item["exitCode"] = float64(*tc.exit)
			}
			client.handleItemNotification("item/completed", map[string]any{"item": item})
			assertToolOutcome(t, got, tc.want, tc.exit, tc.kind)
			if tc.name == "nonzero without output" && got.Output != "" {
				t.Fatalf("expected an empty output, got %q", got.Output)
			}
		})
	}
	var legacy Message
	client := &codexClient{onMessage: func(message Message) { legacy = message }}
	client.handleEvent(map[string]any{"type": "exec_command_end", "call_id": "tool_1", "exit_code": float64(7)})
	assertToolOutcome(t, legacy, &failed, &seven, "nonzero_exit")
}

func TestACPToolOutcome(t *testing.T) {
	passed, failed := false, true
	for _, tc := range []struct {
		status string
		want   *bool
		kind   string
	}{{"completed", &passed, ""}, {"failed", &failed, "failed"}} {
		var result Message
		client := &hermesClient{onMessage: func(message Message) {
			if message.Type == MessageToolResult {
				result = message
			}
		}}
		client.handleToolCallUpdate(json.RawMessage(fmt.Sprintf(
			`{"toolCallId":"tool_1","status":%q,"output":"fixture"}`, tc.status)))
		assertToolOutcome(t, result, tc.want, nil, tc.kind)
	}
}

func TestACPStatuslessOutputDoesNotCompleteToolCall(t *testing.T) {
	var messages []Message
	client := &hermesClient{onMessage: func(message Message) { messages = append(messages, message) }}
	client.handleToolCallStart(json.RawMessage(`{"toolCallId":"call_1","title":"terminal","rawInput":{"command":"false"}}`))
	for _, update := range []string{
		`{"toolCallId":"call_1","rawOutput":"partial one"}`,
		`{"toolCallId":"call_1","rawOutput":"partial two"}`,
	} {
		client.handleToolCallUpdate(json.RawMessage(update))
		if len(messages) != 1 || messages[0].Type != MessageToolUse {
			t.Fatalf("statusless output changed the transcript: %+v", messages)
		}
	}
	client.handleToolCallUpdate(json.RawMessage(`{"toolCallId":"call_1","status":"failed","rawOutput":"finished"}`))
	if len(messages) != 2 || messages[0].CallID != messages[1].CallID || messages[1].Output != "finished" {
		t.Fatalf("expected a single paired tool result: %+v", messages)
	}
	failed := true
	assertToolOutcome(t, messages[1], &failed, nil, "failed")
}

func TestAntigravityToolOutcome(t *testing.T) {
	passed, failed := false, true
	zero, seven := int32(0), int32(7)
	for _, tc := range []struct {
		name, state, info string
		want              *bool
		exit              *int32
		kind              string
	}{
		{"success", "DONE", `{"output":"Command exited with code 0."}`, &passed, &zero, ""},
		{"nonzero", "DONE", `{"output":"exited with code 7\nfixture"}`, &failed, &seven, "nonzero_exit"},
		{"step error", "ERROR", "null", &failed, nil, "failed"},
		{"tool error", "DONE", `{"error":{"message":"fixture"}}`, &failed, nil, "failed"},
		{"no tool data", "DONE", "null", nil, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var step antigravityStreamStepUpdate
			if err := json.Unmarshal([]byte(fmt.Sprintf(
				`{"step_index":1,"step_type":"tool","tool_name":"run_command","state":%q,"tool_info":%s}`,
				tc.state, tc.info)), &step); err != nil {
				t.Fatal(err)
			}
			messages := antigravityToolMessages(&step, map[int]antigravityToolState{})
			if len(messages) != 2 {
				t.Fatalf("tool events = %d, want 2", len(messages))
			}
			assertToolOutcome(t, messages[1], tc.want, tc.exit, tc.kind)
		})
	}
}

func TestCodexToolOutcomeUsesDeltasWhenCompletedOutputMissing(t *testing.T) {
	var result Message
	client := &codexClient{onMessage: func(message Message) {
		if message.Type == MessageToolResult {
			result = message
		}
	}}
	item := map[string]any{"type": "commandExecution", "id": "shell_1", "command": "mkdir fixture"}
	client.handleItemNotification("item/started", map[string]any{"item": item})
	client.handleRawNotification("item/commandExecution/outputDelta", map[string]any{"itemId": "shell_1", "delta": "mkdir: fixture: Permis"})
	client.handleRawNotification("item/commandExecution/outputDelta", map[string]any{"itemId": "shell_1", "delta": "sion denied\n"})
	item["exitCode"] = float64(1)
	client.handleItemNotification("item/completed", map[string]any{"item": item})
	failed, one := true, int32(1)
	assertToolOutcome(t, result, &failed, &one, "nonzero_exit")
	if result.Output != "mkdir: fixture: Permission denied\n" || len(client.commandOutputDeltas) != 0 {
		t.Fatalf("completed output=%q, remaining command buffers=%d", result.Output, len(client.commandOutputDeltas))
	}
}
