package handler

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func readToolTelemetry(t *testing.T, userID string, filters url.Values, wantStatus int) toolTelemetryResponse {
	t.Helper()
	req := withMemberEvalCtx(t, newRequestAs(userID, http.MethodGet, "/api/tasks/tool-telemetry?"+filters.Encode(), nil), userID)
	response := testutil.Call(t, testHandler.GetToolTelemetry, req).Want(wantStatus)
	var result toolTelemetryResponse
	if wantStatus == http.StatusOK {
		response.JSON(&result)
	}
	return result
}

func sendToolDropReport(t *testing.T, taskID string, report protocol.ToolDropReport) {
	t.Helper()
	req := testutil.JSONRequest(http.MethodPost, "/api/daemon/tasks/"+taskID+"/messages", map[string]any{
		"messages": []any{}, "tool_drop_report": report,
	})
	req = testutil.WithURLParams(req, "taskId", taskID)
	req.Header.Set("X-User-ID", testUserID)
	testutil.Call(t, testHandler.ReportTaskMessages, req).Want(http.StatusOK)
}

func TestToolTelemetryCompatibilityFiltersAndPurge(t *testing.T) {
	taskID := seedBatchTask(t, "tool telemetry")
	task, err := testHandler.Queries.GetAgentTask(t.Context(), parseUUID(taskID))
	if err != nil {
		t.Fatal(err)
	}
	filters := url.Values{"agent_id": {uuidToString(task.AgentID)}}
	legacyRuntime := dbfx.Runtime(t, "legacy tool telemetry fixture", testutil.Cols{"provider": "claude"})
	legacyIssue := dbfx.Issue(t, "legacy tool run")
	legacyTask := dbfx.Task(t, uuidToString(task.AgentID), testutil.Cols{
		"runtime_id": legacyRuntime, "issue_id": legacyIssue, "status": "completed",
		"started_at": testutil.Raw("now() - interval '1 minute'"), "completed_at": testutil.Raw("now()"),
	})
	legacyBatch := batchMessagesRequest(t, legacyTask, []any{
		map[string]any{"seq": 1, "type": "tool_result", "output": "legacy output"},
	})
	testutil.Call(t, testHandler.ReportTaskMessages, legacyBatch).Want(http.StatusOK)
	oldRows, err := testHandler.Queries.ListTaskMessages(t.Context(), parseUUID(legacyTask))
	if err != nil || len(oldRows) != 1 || oldRows[0].ToolTelemetry != nil {
		t.Fatalf("legacy batch did not keep NULL metadata (rows=%d, error=%v)", len(oldRows), err)
	}
	legacyOnly := readToolTelemetry(t, testUserID, filters, http.StatusOK)
	if legacyOnly.Totals != nil || legacyOnly.Coverage.ObservedRuns != 0 || len(legacyOnly.Recent) != 0 {
		t.Fatalf("legacy-only stats=%+v", legacyOnly)
	}

	fixtures := []any{
		map[string]any{"seq": 1, "type": "tool_result", "idempotency_key": "failure", "output": "",
			"tool_telemetry": map[string]any{"cli": "codex", "failed": true, "exit_code": 1, "failure_kind": "nonzero_exit", "extra": "synthetic_dropped_field"}},
		map[string]any{"seq": 2, "type": "tool_result", "idempotency_key": "ssh", "output": "synthetic private output marker",
			"tool_telemetry": map[string]any{"cli": "codex", "failed": false, "exit_code": 0, "permissions": []string{"ssh_key"}}},
		map[string]any{"seq": 3, "type": "tool_result", "idempotency_key": "unknown", "tool_telemetry": map[string]any{"cli": "codex"}},
		map[string]any{"seq": 4, "type": "tool_result", "idempotency_key": "declined",
			"tool_telemetry": map[string]any{"cli": "codex", "failed": true, "failure_kind": "declined", "permissions": []string{"tool_denied"}}},
		map[string]any{"seq": 5, "type": "tool_result", "idempotency_key": "invalid", "tool_telemetry": "ignored"},
	}
	for range 2 {
		testutil.Call(t, testHandler.ReportTaskMessages, batchMessagesRequest(t, taskID, fixtures)).Want(http.StatusOK)
	}
	report := protocol.ToolDropReport{ID: uuid.NewString(), CLI: "codex", BufferDropped: 2, UploadDropped: 3}
	sendToolDropReport(t, taskID, report)
	sendToolDropReport(t, taskID, report)

	mixed := readToolTelemetry(t, testUserID, filters, http.StatusOK)
	if mixed.Totals == nil || mixed.Totals.Calls != 4 || mixed.Totals.Incidents != 3 ||
		mixed.Totals.Failures != 2 || mixed.Totals.NonzeroExits != 1 || mixed.Totals.PermissionCalls != 2 ||
		mixed.Totals.UnknownOutcomes != 1 || mixed.Permissions["tool_denied"] != 1 || mixed.Errors["exit:1"] != 1 ||
		len(mixed.Recent) != 3 || mixed.Coverage.Runs != 2 || mixed.Coverage.ObservedRuns != 1 ||
		mixed.Coverage.DropReportRuns != 1 || mixed.Coverage.BufferDropped != 2 || mixed.Coverage.UploadDropped != 3 {
		t.Fatalf("mixed stats=%+v, totals=%+v", mixed, mixed.Totals)
	}
	raw, _ := json.Marshal(mixed)
	if strings.Contains(string(raw), "synthetic") {
		t.Fatal("statistics returned raw output or an unrecognized metadata field")
	}
	filters.Set("cli", "codex")
	filters.Set("kind", "ssh_key")
	filters.Set("runtime_id", uuidToString(task.RuntimeID))
	filtered := readToolTelemetry(t, testUserID, filters, http.StatusOK)
	if filtered.Totals == nil || filtered.Totals.Calls != 1 || filtered.Totals.Failures != 0 || len(filtered.Recent) != 1 ||
		filtered.Recent[0].Failed == nil || *filtered.Recent[0].Failed || len(filtered.Recent[0].Permissions) != 1 {
		t.Fatalf("filtered stats=%+v, totals=%+v", filtered, filtered.Totals)
	}
	filters.Set("until", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339))
	outsideTime := readToolTelemetry(t, testUserID, filters, http.StatusOK)
	if outsideTime.Totals != nil || len(outsideTime.Recent) != 0 {
		t.Fatalf("time range leak: %+v", outsideTime)
	}
	filters.Del("until")

	dbfx.Exec(t, `UPDATE agent_task_queue SET status='completed', completed_at=now() WHERE id=$1`, taskID)
	req := withURLParam(newRequestAs(testUserID, http.MethodDelete, "/api/tasks/"+taskID+"/messages", nil), "taskId", taskID)
	testutil.Call(t, testHandler.PurgeTaskTranscript, withMemberEvalCtx(t, req, testUserID)).Want(http.StatusOK)
	sendToolDropReport(t, taskID, protocol.ToolDropReport{ID: uuid.NewString(), CLI: "codex", BufferDropped: 1})
	purged := readToolTelemetry(t, testUserID, filters, http.StatusOK)
	if purged.Totals != nil || len(purged.Recent) != 0 || purged.Coverage.DropReportRuns != 0 {
		t.Fatalf("cleared transcript left stats: %+v", purged)
	}
	if stored, err := testHandler.Queries.GetAgentTask(t.Context(), task.ID); err != nil || stored.ToolDropReports != nil {
		t.Fatalf("cleared transcript left drop reports, error=%v", err)
	}
}

func TestToolTelemetryUsesTranscriptAccess(t *testing.T) {
	t.Run("private chat", func(t *testing.T) {
		fixture := seedChatTaskPrivacy(t)
		dbfx.Exec(t, `UPDATE agent_task_queue SET started_at = now() - interval '1 minute' WHERE id=$1`, fixture.chatTaskID)
		dbfx.Exec(t, `UPDATE agent SET tool_details_visibility='everyone' WHERE id=$1`, fixture.agentID)
		insertSyntheticToolFailure(t, fixture.chatTaskID)
		filters := url.Values{"agent_id": {fixture.agentID}}
		assertToolTelemetryAccess(t, fixture.ownerID, fixture.chatTaskID, filters, true)
		assertToolTelemetryAccess(t, testUserID, fixture.chatTaskID, filters, false)
	})

	t.Run("private project", func(t *testing.T) {
		fixture := newPrivateProjectFixture(t)
		runtimeID := handlerTestRuntimeID(t)
		agentID := dbfx.Agent(t, "tool access agent", runtimeID, testutil.Cols{"tool_details_visibility": "everyone"})
		taskID := dbfx.Task(t, agentID, testutil.Cols{
			"runtime_id": runtimeID, "issue_id": fixture.secretIssue, "status": "running", "started_at": testutil.Raw("now()"),
		})
		insertSyntheticToolFailure(t, taskID)
		filters := url.Values{"agent_id": {agentID}}
		assertToolTelemetryAccess(t, fixture.insider, taskID, filters, true)
		assertToolTelemetryAccess(t, fixture.outsider, taskID, filters, false)
		assertToolTelemetryAccess(t, fixture.outsideAdmin, taskID, filters, false)
		privateAgent := readToolTelemetry(t, fixture.insider, filters, http.StatusOK)
		if len(privateAgent.Agents) != 1 || privateAgent.Agents[0].Name != "" || privateAgent.Recent[0].AgentName != "" {
			t.Fatal("statistics exposed the name of a private agent")
		}

		dbfx.Exec(t, `UPDATE agent SET tool_details_visibility='restricted' WHERE id=$1`, agentID)
		redacted := readToolTelemetry(t, fixture.insider, filters, http.StatusOK)
		if redacted.Totals != nil || len(redacted.Recent) != 0 || redacted.Coverage.Runs != 0 {
			t.Fatalf("restricted tool details contributed statistics: %+v", redacted)
		}
	})

	readToolTelemetry(t, testUserID, url.Values{"since": {"invalid"}}, http.StatusBadRequest)
	readToolTelemetry(t, testUserID, url.Values{"kind": {"unexpected"}}, http.StatusBadRequest)
}

func insertSyntheticToolFailure(t *testing.T, taskID string) {
	t.Helper()
	dbfx.Insert(t, "task_message", testutil.Cols{
		"task_id": taskID, "seq": 87, "type": "tool_result",
		"tool_telemetry": testutil.Raw(`'{"cli":"codex","failed":true,"failure_kind":"failed"}'::jsonb`),
	})
}

func assertToolTelemetryAccess(t *testing.T, userID, taskID string, filters url.Values, allowed bool) {
	t.Helper()
	result := readToolTelemetry(t, userID, filters, http.StatusOK)
	status := http.StatusNotFound
	if allowed {
		status = http.StatusOK
		if len(result.Recent) != 1 || result.Recent[0].TaskID != taskID || result.Totals == nil || result.Totals.Incidents != 1 {
			t.Fatalf("authorized run stats=%+v", result)
		}
	} else if len(result.Recent) != 0 || result.Totals != nil || result.Coverage.ObservedRuns != 0 {
		t.Fatalf("inaccessible run contributed stats: %+v", result)
	}
	req := withURLParam(newRequestAs(userID, http.MethodGet, "/api/tasks/"+taskID+"/log-context", nil), "taskId", taskID)
	testutil.Call(t, testHandler.GetToolTelemetryRun, withMemberEvalCtx(t, req, userID)).Want(status)
}

func TestToolTelemetryGroupsRuntimesOnSameMachine(t *testing.T) {
	machine := uuid.NewString()
	codex := dbfx.Runtime(t, "tool fixture Codex", testutil.Cols{"provider": "codex", "daemon_id": machine})
	claude := dbfx.Runtime(t, "tool fixture Claude", testutil.Cols{"provider": "claude", "daemon_id": machine})
	agentID := dbfx.Agent(t, "tool mixture", codex)
	for _, runtimeID := range []string{codex, claude} {
		taskID := dbfx.Task(t, agentID, testutil.Cols{
			"runtime_id": runtimeID, "issue_id": dbfx.Issue(t, "tool mixture"),
			"status": "running", "started_at": testutil.Raw("now()"),
		})
		if runtimeID == codex {
			insertSyntheticToolFailure(t, taskID)
		}
	}
	for _, runtimeID := range []string{codex, claude} {
		result := readToolTelemetry(t, testUserID, url.Values{"agent_id": {agentID}, "machine_id": {runtimeID}}, http.StatusOK)
		if len(result.Machines) != 1 || len(result.Machines[0].RuntimeIDs) != 2 || result.Coverage.Runs != 2 ||
			result.Coverage.ObservedRuns != 1 || result.Totals == nil || result.Totals.Incidents != 1 {
			t.Fatalf("machine did not group both runtimes: %+v", result)
		}
	}
}
