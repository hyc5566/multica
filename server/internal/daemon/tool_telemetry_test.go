package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/pkg/agent"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func TestToolPermissionClassification(t *testing.T) {
	passed, failed := false, true
	for _, tc := range []struct {
		name, cli, tool, command, output string
		failed                           *bool
		want                             []string
		truncated                        bool
	}{
		{"past preview", "codex", "exec_command", "mkdir denied/subdir", strings.Repeat("x", 9000) + "\nmkdir: denied/subdir: Permission denied", &failed, []string{"file_permission"}, true},
		{"compound succeeded", "claude", "Bash", "echo start; ssh example.test; true", `[{"type":"text","text":"build@example.test: Permission denied (publickey).\nfinished"}]`, &passed, []string{"ssh_key"}, false},
		{"file read", "claude", "Read", "", `"HTTP/2 403\nPermission denied\nbuild@example.test: Permission denied (publickey)."`, &passed, nil, false},
		{"shell file read", "codex", "exec_command", "cat notes.txt", "HTTP/2 403\nssh: Permission denied (publickey).", &passed, nil, false},
		{"comment read", "codex", "mcp__app__list_comments", "", "A comment quotes HTTP 403 Permission denied.", nil, nil, false},
		{"printed command", "codex", "exec_command", "echo 'example; ssh fake'", "build@example.test: Permission denied (publickey).", &passed, nil, false},
		{"network call", "codex", "exec_command", "/bin/bash -lc 'curl --fail https://example.test; true'", "curl: (22) The requested URL returned error: 403", &passed, []string{"http_403"}, false},
		{"Codex sandbox declined", "codex", "exec_command", "mkdir denied/subdir", "Command denied by sandbox", &failed, []string{"tool_denied"}, false},
		{"comment body via CLI", "codex", "exec_command", "multica issue comment list fixture", "HTTP/2 403\nPermission denied", &passed, nil, false},
		{"CLI denied", "claude", "Bash", "", `"The user doesn't want to proceed with this tool use."`, &failed, []string{"tool_denied"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := toolResultData(tc.cli, tc.tool, tc.command, agent.Message{Output: tc.output, ToolOutcome: agent.ToolOutcome{Failed: tc.failed}})
			if !slices.Equal(result.ToolTelemetry.Permissions, tc.want) || *result.OutputTruncated != tc.truncated ||
				result.ToolTelemetry.Failed != tc.failed {
				t.Fatalf("telemetry=%+v truncated=%v", result.ToolTelemetry, *result.OutputTruncated)
			}
			if tc.truncated && strings.Contains(result.Output, "Permission denied") {
				t.Fatal("fixture diagnostic must be outside the uploaded preview")
			}
		})
	}
}

func TestToolDropReportAfterTranscriptRetries(t *testing.T) {
	t.Parallel()
	var attempts atomic.Int64
	var report atomic.Pointer[protocol.ToolDropReport]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch struct {
			Messages []TaskMessageData        `json:"messages"`
			Report   *protocol.ToolDropReport `json:"tool_drop_report"`
		}
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if batch.Report == nil {
			attempts.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		report.Store(batch.Report)
		fmt.Fprint(w, `{"status":"ok"}`)
	}))
	defer server.Close()
	d := &Daemon{client: NewClient(server.URL), logger: slog.Default()}
	b := scriptedBackend{messages: textMessages(1, "synthetic"), pause: 900 * time.Millisecond}
	result, _, err := d.executeAndDrain(t.Context(), b, "", agent.ExecOptions{Provider: "codex"}, slog.Default(), "synthetic", "", &atomic.Int32{})
	if err != nil || result.Status != "completed" || attempts.Load() != taskMessageReportAttempts {
		t.Fatalf("result=%s err=%v attempts=%d", result.Status, err, attempts.Load())
	}
	if got := report.Load(); got == nil || got.BufferDropped != 0 || got.UploadDropped != 1 || got.CLI != "codex" {
		t.Fatalf("drop report=%+v", got)
	}
}

func TestToolTelemetryNewDaemonWithLegacyServerDecoder(t *testing.T) {
	var accepted atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Old servers only read messages and their original fields. A batch
		// with no messages is acknowledged before accessing a run.
		var old struct {
			Messages []struct {
				Seq    int    `json:"seq"`
				Type   string `json:"type"`
				Output string `json:"output"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&old); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for _, row := range old.Messages {
			if row.Seq != 1 || row.Type != "tool_result" || row.Output != "synthetic" {
				t.Errorf("legacy row changed: %+v", row)
			}
			accepted.Add(1)
		}
		fmt.Fprint(w, `{"status":"ok"}`)
	}))
	defer server.Close()
	client := NewClient(server.URL)
	row := toolResultData("codex", "exec_command", "false", agent.Message{Output: "synthetic"})
	row.Seq = 1
	if _, err := client.ReportTaskMessages(context.Background(), "fixture", []TaskMessageData{row}, 0); err != nil {
		t.Fatal(err)
	}
	if err := client.ReportToolDrops(t.Context(), "fixture", protocol.ToolDropReport{CLI: "codex"}); err != nil {
		t.Fatal(err)
	}
	if accepted.Load() != 1 {
		t.Fatalf("legacy server accepted %d transcript rows", accepted.Load())
	}
}
