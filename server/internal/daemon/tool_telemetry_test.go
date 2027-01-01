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

func TestToolPermissionShellForms(t *testing.T) {
	const denial = "build@example.test: Permission denied (publickey)."
	for _, tc := range []struct {
		name, invoked, textOnly string
	}{
		{"newline", "cd /tmp\nssh h true", "cd /tmp\nprintf '%s' 'ssh h true'"},
		{"leading comment", "# Connect to the fixture\nssh h true", "# ssh h true\ncat notes.txt"},
		{"loop", "for h in a b; do ssh \"$h\" true; done", "for h in ssh a b; do printf '%s' \"$h\"; done"},
		{"substitution", "o=$(ssh h true)", "o='$(ssh h true)'; printf '%s' \"$o\""},
		{"timeout", "timeout 20 ssh h true", "timeout 20 cat ssh-notes.txt"},
		{"sudo", "sudo -n -u tester ssh h true", "sudo -n -u tester cat ssh-notes.txt"},
		{"env", "env -i FIXTURE=1 /usr/bin/ssh h true", "env -i TOOL=ssh cat notes.txt"},
		{"nested wrappers", "timeout -k 1s 20s env -u FIXTURE sudo -n -- /usr/bin/ssh h true", "timeout -k 1s 20s env -u FIXTURE sudo -n -- grep ssh notes.txt"},
		{"shell command string", "bash -lc 'cd /tmp; ssh h true'", "bash -lc \"cat <<'EOF'\nssh h true\nEOF\""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := agent.Message{Output: denial}
			if got := toolPermissionSignals("codex", "exec_command", tc.invoked, msg); !slices.Equal(got, []string{"ssh_key"}) {
				t.Errorf("invocation signal = %v, want SSH denial", got)
			}
			if got := toolPermissionSignals("codex", "exec_command", tc.textOnly, msg); len(got) > 0 {
				t.Errorf("data or comments matched an invocation: %v", got)
			}
		})
	}
}

func TestToolPermissionDiagnosticForms(t *testing.T) {
	passed, failed := false, true
	for _, tc := range []struct {
		name, provider, command, output, want, reader string
		readerFailed                                  bool
	}{
		{"Claude tool use", "claude", "true", "Permission for this tool use was denied. The tool was not allowed.", "tool_denied", "cat notes.txt", false},
		{"Claude auto mode", "claude", "true", "Permission for this action was denied by the Claude Code auto mode.", "tool_denied", "cat notes.txt", false},
		{"Claude with command", "claude", "true", "Permission to use Bash with command true has been denied.", "tool_denied", "cat notes.txt", false},
		{"Claude request", "claude", "true", "Claude requested permissions to use a fixture tool, but you haven't granted it yet.", "tool_denied", "cat notes.txt", false},
		{"Codex policy", "codex", "true", "`true` rejected: blocked by policy", "tool_denied", "cat notes.txt", false},
		{"Codex policy multiline", "codex", "true\nfalse", "`true\nfalse` rejected: blocked by policy", "tool_denied", "cat notes.txt", false},
		{"cat denial", "codex", "cat fixture.txt", "cat: fixture.txt: Permission denied", "file_permission", "cat notes.txt", false},
		{"ls denial", "codex", "ls fixture-dir", "ls: cannot open directory 'fixture-dir': Permission denied", "file_permission", "cat notes.txt", true},
		{"script denial", "codex", "./fixture.sh", "bash: line 1: ./fixture.sh: Permission denied", "file_permission", "cat notes.txt", true},
		{"redirection denial", "codex", "echo x > /etc/x", "bash: line 1: /etc/x: Permission denied", "file_permission", "echo x", true},
		{"git HTTPS", "codex", "git push", "fatal: unable to access 'https://example.test/fixture/': The requested URL returned error: 403", "http_403", "git show HEAD", true},
		{"git bare HTTPS", "codex", "git -C fixture push", "The requested URL returned error: 403", "http_403", "git show HEAD -- push", true},
		{"gh bare HTTP", "codex", "gh api sample", "HTTP 403: Forbidden (https://example.test)", "http_403", "gh issue view 42 --comments", false},
		{"Multica CLI alias", "codex", `"$MULTICA_CLI_PATH" issue comment list fixture`, "You do not have permission to access this resource. Check that you are in the right workspace, or ask an administrator to grant access.", "http_403", `"$MULTICA_CLI_PATH" issue comment list fixture`, false},
		{"Multica CLI localized", "codex", "${MULTICA_CLI_PATH} issue get fixture", "无权访问该资源。请确认当前 workspace 是否正确，或联系管理员授予权限。", "http_403", "cat notes.txt", true},
		{"Multica CLI request ID", "codex", "/fixture/multica issue get fixture", "Unable to look up fixture (HTTP 401, request_id=fixture-request)", "http_401", "gh issue view 42 --comments", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := tc.output
			if tc.provider == "claude" {
				encoded, err := json.Marshal(output)
				if err != nil {
					t.Fatal(err)
				}
				output = string(encoded)
			}
			msg := agent.Message{Output: output, ToolOutcome: agent.ToolOutcome{Failed: &failed}}
			if got := toolPermissionSignals(tc.provider, "bash", tc.command, msg); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("diagnostic classification = %v, want %s", got, tc.want)
			}
			msg.ToolOutcome.Failed = &passed
			if tc.readerFailed {
				msg.ToolOutcome.Failed = &failed
			}
			if got := toolPermissionSignals(tc.provider, "bash", tc.reader, msg); len(got) > 0 {
				t.Errorf("reader content counted as a diagnostic: %v", got)
			}
		})
	}

	t.Run("diagnostic mentioned in failed Claude tool output", func(t *testing.T) {
		msg := agent.Message{
			Output:      `"A review quotes this diagnostic:\nPermission for this tool use was denied."`,
			ToolOutcome: agent.ToolOutcome{Failed: &failed},
		}
		if got := toolPermissionSignals("claude", "Bash", "cat notes.txt", msg); len(got) > 0 {
			t.Errorf("content line matched the provider envelope: %v", got)
		}
	})
}

func TestToolPermissionHTTPDiagnosticLines(t *testing.T) {
	const (
		ghBare403       = "HTTP 403: Resource not accessible by integration (https://api.github.com/user)"
		ghTail403       = "gh: Resource not accessible by integration (HTTP 403)"
		ghTail401       = "gh: Bad credentials (HTTP 401)"
		ghJSON403       = `{"message":"Resource not accessible by integration","documentation_url":"https://docs.github.com/rest","status":"403"}`
		ghJSON401       = `{"message":"Bad credentials","documentation_url":"https://docs.github.com/rest","status":"401"}`
		multica403      = "You do not have permission to access this resource. Check that you are in the right workspace, or ask an administrator to grant access."
		multica401      = "Your session has expired or you are not signed in. Run `multica login` to sign in again. On a self-hosted or non-OAuth setup, ask your administrator for valid credentials."
		multicaCall     = `"$MULTICA_CLI_PATH" issue comment list fixture`
		claudeExit      = "Exit code 1\n"
		antigravityExit = "exited with code 1\n"
	)
	for _, tc := range []struct {
		name, provider, tool, command, output, want string
		failed                                      bool
	}{
		{"Codex gh first line", "codex", "exec_command", "gh api user", ghBare403, "http_403", true},
		{"Codex Multica first line", "codex", "exec_command", multicaCall, multica403, "http_403", true},
		{"Claude gh bare 403", "claude", "Bash", "gh api user", claudeExit + "\n" + ghBare403, "http_403", true},
		{"Claude gh prefixed 403", "claude", "Bash", "gh api user", claudeExit + ghTail403, "http_403", true},
		{"Claude gh prefixed 401", "claude", "Bash", "gh api user", "Exit code 1\r\n" + ghTail401, "http_401", true},
		{"Claude Multica 403 without request ID", "claude", "Bash", multicaCall, claudeExit + multica403, "http_403", true},
		{"Claude Multica 403 with request ID", "claude", "Bash", multicaCall, claudeExit + multica403 + " (HTTP 403, request_id=fixture-request)", "http_403", true},
		{"Claude Multica 401", "claude", "Bash", multicaCall, claudeExit + multica401, "http_401", true},
		{"Antigravity Multica 403", "antigravity", "run_command", multicaCall, antigravityExit + multica403, "http_403", true},
		{"Antigravity Multica 401 after tool error", "antigravity", "run_command", multicaCall, "Tool error: tool failed\nCommand exited with code 1.\n" + multica401, "http_401", true},
		{"Codex gh JSON then 403", "codex", "exec_command", "gh api user", "{\"message\":\"Resource not accessible by integration\"}\n" + ghTail403 + "\n", "http_403", true},
		{"Claude gh JSON then 401", "claude", "Bash", "gh api user", claudeExit + "{\"message\":\"Bad credentials\"}\n" + ghTail401, "http_401", true},
		{"Codex gh JSON joined to 403", "codex", "exec_command", "gh api user", ghJSON403 + ghTail403 + "\n", "http_403", true},
		{"Claude gh JSON joined to 401", "claude", "Bash", "gh api user", claudeExit + ghJSON401 + ghTail401, "http_401", true},
		{"Codex gh multiline JSON joined to 403", "codex", "exec_command", "gh api user", "{\n  \"message\": \"Example text mentions }gh: within JSON\"\n}" + ghTail403, "http_403", true},
		{"Failed reader printing the joined gh diagnostic", "codex", "exec_command", "cat notes.txt; false", ghJSON403 + ghTail403, "", true},
		{"Failed gh with malformed JSON prefix", "codex", "exec_command", "gh api user", `{"message":}` + ghTail403, "", true},
		{"Codex gh JSON joined to 404", "codex", "exec_command", "gh api user", `{"message":"Not Found","documentation_url":"https://docs.github.com/rest","status":"404"}gh: Not Found (HTTP 404)`, "", true},
		{"Claude Git bare 403", "claude", "Bash", "git push", claudeExit + "The requested URL returned error: 403", "http_403", true},
		{"Claude curl HTTP header", "claude", "Bash", "curl -sSI --fail https://example.test", claudeExit + "HTTP/2 401\r\ncontent-length: 0\r\n", "http_401", true},
		{"Successful Multica comment list quoting formatter", "claude", "Bash", multicaCall, multica403 + " (HTTP 403, request_id=fixture-request)", "", false},
		{"Successful gh comments quoting diagnostic", "codex", "exec_command", "gh issue view 42 --comments", "Comment body:\n" + ghTail403, "", false},
		{"Successful compound gh command", "claude", "Bash", "gh api user; true", ghTail403, "", false},
		{"Successful compound Multica command", "claude", "Bash", multicaCall + "; true", multica403, "", false},
		{"Failed reader quoting gh and header", "claude", "Bash", "cat notes.txt", claudeExit + ghTail403, "", true},
		{"Failed gh with diagnostic in the middle of content", "codex", "exec_command", "gh api user", "Content starts\n" + ghTail403 + "\nContent continues", "", true},
		{"Failed gh with bare HTTP in the body", "codex", "exec_command", "gh api user", "Content starts\n" + ghBare403, "", true},
		{"Codex exit header lookalike", "codex", "exec_command", multicaCall, claudeExit + multica403, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := tc.output
			if tc.provider == "claude" {
				encoded, err := json.Marshal(output)
				if err != nil {
					t.Fatal(err)
				}
				output = string(encoded)
			}
			msg := agent.Message{Output: output, ToolOutcome: agent.ToolOutcome{Failed: &tc.failed}}
			var want []string
			if tc.want != "" {
				want = []string{tc.want}
			}
			if got := toolPermissionSignals(tc.provider, tc.tool, tc.command, msg); !slices.Equal(got, want) {
				t.Errorf("HTTP classification = %v, want %v", got, want)
			}
		})
	}
}
