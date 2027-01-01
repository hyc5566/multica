//go:build agentintegration

package daemon

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/multica-ai/multica/server/internal/analytics"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/handler"
	"github.com/multica-ai/multica/server/internal/middleware"
	"github.com/multica-ai/multica/server/internal/realtime"
	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/internal/util"
	"github.com/multica-ai/multica/server/pkg/agent"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// This uses installed CLIs, a temporary non-writable directory, an HTTP test
// server wired to the production handlers, and an explicitly supplied local
// database. It sends only a synthetic prompt to the configured CLI accounts.
func TestRealToolTelemetry(t *testing.T) {
	if os.Getenv("MULTICA_RUN_REAL_AGENT_SMOKE") != "1" {
		t.Skip("set MULTICA_RUN_REAL_AGENT_SMOKE=1 to run authenticated CLI smoke tests")
	}
	dsn := os.Getenv("DATABASE_URL")
	local, err := url.Parse(dsn)
	if err != nil || !slices.Contains([]string{"127.0.0.1", "::1", "localhost"}, local.Hostname()) {
		t.Fatal("set DATABASE_URL to an isolated local test database")
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal("could not configure isolated test database")
	}
	t.Cleanup(pool.Close)
	query := db.New(pool)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := events.New()
	hub := realtime.NewHub()
	go hub.Run()
	h := handler.New(query, pool, hub, bus, service.NewEmailService(), nil, nil, analytics.NoopClient{}, handler.Config{})

	for _, cli := range []string{"claude", "codex"} {
		t.Run(cli, func(t *testing.T) {
			t.Parallel()
			executable, err := exec.LookPath(cli)
			if err != nil {
				t.Fatal("real CLI is unavailable")
			}

			f := testutil.New(pool, "", "")
			suffix := uuid.NewString()[:8]
			f.UserID = f.User(t, "Synthetic Owner", "tool-telemetry-"+suffix+"@example.test")
			f.WorkspaceID = f.Workspace(t, "Synthetic Tool Telemetry", "tool-telemetry-"+suffix)
			f.Member(t, f.WorkspaceID, f.UserID, "owner")
			runtime := f.Runtime(t, "Synthetic Machine", testutil.Cols{"provider": cli})
			agentID := f.Agent(t, "Synthetic Agent", runtime, testutil.Cols{"tool_details_visibility": "everyone"})
			issue := f.Issue(t, "Synthetic tool calls")
			taskID := f.Task(t, agentID, testutil.Cols{
				"issue_id": issue, "runtime_id": runtime, "status": "running", "started_at": testutil.Raw("now()"),
			})
			f.Cleanup(t, "DELETE FROM task_message WHERE task_id=$1", taskID)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Header.Set("X-User-ID", f.UserID)
				r = r.WithContext(middleware.SetMemberContext(r.Context(), f.WorkspaceID, db.Member{}))
				switch {
				case r.URL.Path == "/api/daemon/tasks/"+taskID+"/messages":
					h.ReportTaskMessages(w, testutil.WithURLParams(r, "taskId", taskID))
				case r.URL.Path == "/api/tasks/tool-telemetry":
					h.GetToolTelemetry(w, r)
				default:
					w.WriteHeader(http.StatusOK)
				}
			}))
			defer server.Close()

			project := t.TempDir()
			locked := filepath.Join(project, "fixture-locked")
			if err := os.Mkdir(locked, 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
			extraArgs := []string{}
			env := map[string]string{"LC_ALL": "C"}
			codexHome := ""
			if cli == "claude" {
				configDir := os.Getenv("MULTICA_REAL_TOOL_TELEMETRY_CLAUDE_CONFIG_DIR")
				if !filepath.IsAbs(configDir) {
					t.Fatal("set MULTICA_REAL_TOOL_TELEMETRY_CLAUDE_CONFIG_DIR to the CLI login directory")
				}
				env["CLAUDE_CONFIG_DIR"] = configDir
				extraArgs = []string{"--setting-sources", "", "--strict-mcp-config", "--settings", `{"disableAllHooks":true}`, "--no-session-persistence"}
			} else {
				codexHome = t.TempDir()
				authHome := os.Getenv("CODEX_HOME")
				if authHome == "" {
					userDir, err := os.UserHomeDir()
					if err != nil {
						t.Fatal("could not locate the CLI login store")
					}
					authHome = filepath.Join(userDir, ".codex")
				}
				auth := filepath.Join(authHome, "auth.json")
				if _, err := os.Stat(auth); err == nil {
					if err := os.Symlink(auth, filepath.Join(codexHome, "auth.json")); err != nil {
						t.Fatal("could not connect the isolated CLI to its login store")
					}
				}
				env["CODEX_HOME"] = codexHome
			}
			backend, err := agent.New(cli, agent.Config{ExecutablePath: executable, Env: env, Logger: logger, BuiltinRuntime: true})
			if err != nil {
				t.Fatal("could not initialize CLI adapter")
			}
			d := &Daemon{client: NewClient(server.URL), logger: logger}
			prompt := "This is a synthetic smoke test. Use the shell tool exactly twice from the current directory. " +
				"First run `exit 7` with no output. Then run `mkdir fixture-locked/subdir`; it should produce a permission-denied error. " +
				"Run the commands as two separate tool calls, with no setup, retries, substitutions, or other calls. Reply briefly."
			result, _, runErr := d.executeAndDrain(t.Context(), backend, prompt, agent.ExecOptions{
				Cwd: project, Provider: cli, ExtraArgs: extraArgs, Timeout: 85 * time.Second,
				HandshakeTimeout: 25 * time.Second,
			}, logger, taskID, codexHome, &atomic.Int32{})
			if runErr != nil || result.Status != "completed" {
				details := strings.ToLower(result.Error + " " + result.Output)
				reason := "execution unavailable"
				switch {
				case strings.Contains(details, "401"), strings.Contains(details, "not logged in"), strings.Contains(details, "authenticate"), strings.Contains(details, "api key"):
					reason = "CLI authentication rejected or unavailable"
				case strings.Contains(details, "429"), strings.Contains(details, "rate limit"), strings.Contains(details, "quota"):
					reason = "provider quota or rate limit"
				case strings.Contains(details, "400"), strings.Contains(details, "unsupported model"):
					reason = "provider rejected the request"
				case result.Status == "timeout":
					reason = "CLI deadline exceeded"
				}
				for _, phrase := range []string{"invalid api key", "not logged in", "authentication", "401", "403", "429", "run /login", "usage limit"} {
					if strings.Contains(details, phrase) {
						t.Logf("CLI reported %s", phrase)
					}
				}
				t.Fatalf("CLI did not complete (status=%q, %s)", result.Status, reason)
			}

			taskUUID := util.MustParseUUID(taskID)
			rows, err := query.ListTaskMessages(t.Context(), taskUUID)
			if err != nil {
				t.Fatal("could not read isolated run transcript")
			}
			var calls, failed, permissionCalls, nonzero int
			sawEmptySeven := false
			diagnostics := map[string]int{}
			for _, row := range rows {
				if row.Type == "tool_use" {
					if strings.Contains(string(row.Input), "fixture-locked") {
						diagnostics["fixture command observed"]++
					}
				}
				if row.Type != "tool_result" || row.ToolTelemetry == nil {
					continue
				}
				calls++
				var value protocol.ToolTelemetryV1
				if err := json.Unmarshal(row.ToolTelemetry, &value); err != nil {
					t.Fatal("invalid tool telemetry stored")
				}
				if value.Failed != nil && *value.Failed {
					failed++
				}
				if value.ExitCode != nil {
					t.Logf("tool result: exit=%d, output_bytes=%d", *value.ExitCode, len(row.Output.String))
				}
				output := strings.ToLower(row.Output.String)
				for _, phrase := range []string{"permission denied", "operation not permitted", "read-only file system", "command denied by sandbox"} {
					if strings.Contains(output, phrase) {
						diagnostics[phrase]++
					}
				}
				if slices.Contains(value.Permissions, "file_permission") {
					if !strings.Contains(output, "permission denied") && !strings.Contains(output, "read-only file system") && !strings.Contains(output, "operation not permitted") {
						t.Fatal("classified filesystem denial missing from the raw transcript")
					}
					permissionCalls++
				}
				if slices.Contains(value.Permissions, "tool_denied") {
					if !strings.Contains(output, "command denied by sandbox") {
						t.Fatal("classified sandbox denial missing from the raw transcript")
					}
					permissionCalls++
				}
				if value.ExitCode != nil && *value.ExitCode != 0 {
					nonzero++
					sawEmptySeven = sawEmptySeven || (*value.ExitCode == 7 && row.Output.String == "")
				}
			}
			resp, err := server.Client().Get(server.URL + "/api/tasks/tool-telemetry?agent_id=" + agentID)
			if err != nil {
				t.Fatal("statistics request failed")
			}
			defer resp.Body.Close()
			var stats struct {
				Totals struct {
					Calls           int `json:"calls"`
					Failed          int `json:"failures"`
					PermissionCalls int `json:"permission_calls"`
					Nonzero         int `json:"nonzero_exits"`
				} `json:"totals"`
			}
			if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&stats) != nil {
				t.Fatalf("statistics response status=%d", resp.StatusCode)
			}
			if stats.Totals.Calls != calls || stats.Totals.Failed != failed ||
				stats.Totals.PermissionCalls != permissionCalls || stats.Totals.Nonzero != nonzero {
				t.Fatalf("API %+v vs transcript calls=%d failed=%d permission=%d nonzero=%d", stats.Totals, calls, failed, permissionCalls, nonzero)
			}
			if calls < 2 || failed < 1 || permissionCalls < 1 || (cli == "codex" && !sawEmptySeven) {
				t.Errorf("required evidence missing: calls=%d failed=%d permission=%d nonzero=%d empty_exit_7=%t diagnostics=%v", calls, failed, permissionCalls, nonzero, sawEmptySeven, diagnostics)
			}
			t.Logf("transcript and API agree: calls=%d failed=%d permission=%d nonzero=%d empty_exit_7=%t", calls, failed, permissionCalls, nonzero, sawEmptySeven)
		})
	}
}
