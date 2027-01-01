package handler

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/middleware"
	"github.com/multica-ai/multica/server/pkg/agent"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func isToolPermissionKind(kind string) bool {
	switch kind {
	case "ssh_key", "file_permission", "http_401", "http_403", "tool_denied":
		return true
	default:
		return false
	}
}

func isToolTelemetryCLI(cli string) bool {
	return agent.IsSupportedType(cli) || agent.IsBuiltinRuntime(cli)
}

func encodeToolTelemetry(raw json.RawMessage) string {
	var value protocol.ToolTelemetryV1
	if len(raw) == 0 || len(raw) > 1024 || json.Unmarshal(raw, &value) != nil || !isToolTelemetryCLI(value.CLI) {
		return ""
	}
	switch value.FailureKind {
	case "", "failed", "declined", "nonzero_exit":
	default:
		value.FailureKind = ""
	}
	var permissions []string
	for _, kind := range value.Permissions {
		if isToolPermissionKind(kind) && !slices.Contains(permissions, kind) {
			permissions = append(permissions, kind)
		}
	}
	slices.Sort(permissions)
	value.Permissions = permissions
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func parseToolDropReport(raw json.RawMessage) *protocol.ToolDropReport {
	var report protocol.ToolDropReport
	if len(raw) == 0 || len(raw) > 1024 || json.Unmarshal(raw, &report) != nil ||
		!isToolTelemetryCLI(report.CLI) || report.BufferDropped < 0 || report.UploadDropped < 0 {
		return nil
	}
	id, err := uuid.Parse(report.ID)
	if err != nil || id == uuid.Nil {
		return nil
	}
	report.ID = id.String()
	return &report
}

type toolTelemetryTotals struct {
	Calls           int64 `json:"calls"`
	Incidents       int64 `json:"incidents"`
	Failures        int64 `json:"failures"`
	NonzeroExits    int64 `json:"nonzero_exits"`
	PermissionCalls int64 `json:"permission_calls"`
	UnknownOutcomes int64 `json:"unknown_outcomes"`
}

type toolTelemetryDay struct {
	Day string `json:"day"`
	toolTelemetryTotals
}

type toolTelemetryCoverage struct {
	ID             string   `json:"id,omitempty"`
	RuntimeIDs     []string `json:"runtime_ids,omitempty"`
	Runs           int      `json:"runs"`
	ObservedRuns   int      `json:"observed_runs"`
	DropReportRuns int      `json:"drop_report_runs"`
	BufferDropped  int64    `json:"buffer_dropped"`
	UploadDropped  int64    `json:"upload_dropped"`
}

type toolTelemetryDimension struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type toolTelemetryDetail struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"task_id"`
	AgentID   string    `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	RuntimeID string    `json:"runtime_id"`
	IssueID   string    `json:"issue_id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	protocol.ToolTelemetryV1
}

type toolTelemetryResponse struct {
	Coverage    toolTelemetryCoverage    `json:"coverage"`
	Totals      *toolTelemetryTotals     `json:"totals"`
	Trend       []toolTelemetryDay       `json:"trend"`
	Permissions map[string]int64         `json:"permission_ranking"`
	Errors      map[string]int64         `json:"error_ranking"`
	Machines    []toolTelemetryCoverage  `json:"machines"`
	Agents      []toolTelemetryDimension `json:"agents"`
	CLIs        []string                 `json:"clis"`
	Recent      []toolTelemetryDetail    `json:"recent"`
}

type toolTelemetryRun struct {
	row      db.ListToolTelemetryRunsRow
	observed bool
	reported bool
	buffer   int64
	upload   int64
}

func (h *Handler) GetToolTelemetry(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wsID := middleware.WorkspaceIDFromContext(ctx)
	workspace, ok := parseUUIDOrBadRequest(w, wsID, "workspace_id")
	if !ok {
		return
	}
	values := r.URL.Query()
	until := time.Now().UTC()
	since := time.Time{}
	for _, param := range []struct {
		name string
		dest *time.Time
	}{{"until", &until}, {"since", &since}} {
		if value := values.Get(param.name); value != "" {
			parsed, err := time.Parse(time.RFC3339, value)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid "+param.name)
				return
			}
			*param.dest = parsed.UTC()
		}
	}
	if since.IsZero() {
		since = until.AddDate(0, 0, -7)
	}
	if !since.Before(until) || until.Sub(since) > 31*24*time.Hour {
		writeError(w, http.StatusBadRequest, "expected a time range of up to 31 days")
		return
	}
	cli, kind := values.Get("cli"), values.Get("kind")
	if cli != "" && !isToolTelemetryCLI(cli) {
		writeError(w, http.StatusBadRequest, "invalid cli")
		return
	}
	switch kind {
	case "", "permission", "failed", "declined", "nonzero_exit":
	default:
		if !isToolPermissionKind(kind) {
			writeError(w, http.StatusBadRequest, "invalid kind")
			return
		}
	}

	params := db.ListToolTelemetryRunsParams{
		WorkspaceID: workspace,
		SinceTime:   pgtype.Timestamptz{Time: since, Valid: true},
		UntilTime:   pgtype.Timestamptz{Time: until, Valid: true},
	}
	for _, filter := range []struct {
		name string
		dest *pgtype.UUID
	}{{"agent_id", &params.AgentID}, {"runtime_id", &params.RuntimeID}, {"machine_id", &params.MachineID}} {
		if value := values.Get(filter.name); value != "" {
			id, ok := parseUUIDOrBadRequest(w, value, filter.name)
			if !ok {
				return
			}
			*filter.dest = id
		}
	}

	rows, err := h.Queries.ListToolTelemetryRuns(ctx, params)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load tool telemetry")
		return
	}

	taskIDs := make([]pgtype.UUID, 0, len(rows))
	runs := make(map[pgtype.UUID]*toolTelemetryRun, len(rows))
	type statsAgentAccess struct {
		audience toolDetailsAudience
		name     string
	}
	agents := map[pgtype.UUID]statsAgentAccess{}
	actorType, actorID := h.resolveActor(r, requestUserID(r), wsID)
	reader := h.toolDetailsReader(r, wsID)
	clis := map[string]bool{}
	for _, row := range rows {
		task := row.AgentTaskQueue
		status, message := h.taskTranscriptAccess(r, task)
		if status == http.StatusNotFound {
			continue
		}
		if status != http.StatusOK {
			writeError(w, status, message)
			return
		}
		access, cached := agents[task.AgentID]
		if !cached {
			access.audience, err = h.loadToolDetailsAudience(ctx, task.AgentID)
			if err != nil && !isNotFound(err) {
				writeError(w, http.StatusInternalServerError, "failed to load tool telemetry")
				return
			}
			if access.audience.allows(reader) && h.canAccessPrivateAgent(ctx, db.Agent{
				ID: task.AgentID, OwnerID: row.AgentOwnerID, PermissionMode: row.AgentPermissionMode,
			}, actorType, actorID, wsID) {
				access.name = row.AgentName
			}
			agents[task.AgentID] = access
		}
		if !access.audience.allows(reader) {
			continue
		}
		row.AgentName = access.name
		run := &toolTelemetryRun{row: row}
		var reports map[string]struct {
			protocol.ToolDropReport
			RecordedAt time.Time `json:"recorded_at"`
		}
		_ = json.Unmarshal(task.ToolDropReports, &reports)
		for _, report := range reports {
			if report.RecordedAt.Before(since) || !report.RecordedAt.Before(until) {
				continue
			}
			clis[report.CLI] = true
			if cli == "" || cli == report.CLI {
				run.observed, run.reported = true, true
				run.buffer += report.BufferDropped
				run.upload += report.UploadDropped
			}
		}
		runs[task.ID] = run
		taskIDs = append(taskIDs, task.ID)
	}

	result := toolTelemetryResponse{
		Trend: []toolTelemetryDay{}, Permissions: map[string]int64{}, Errors: map[string]int64{},
		Machines: []toolTelemetryCoverage{}, Agents: []toolTelemetryDimension{}, CLIs: []string{}, Recent: []toolTelemetryDetail{},
	}
	days := map[string]*toolTelemetryTotals{}
	totals := &toolTelemetryTotals{}
	if len(taskIDs) > 0 {
		buckets, err := h.Queries.ListToolTelemetryBuckets(ctx, db.ListToolTelemetryBucketsParams{
			TaskIds: taskIDs, SinceTime: params.SinceTime, UntilTime: params.UntilTime, Cli: cli,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load tool telemetry")
			return
		}
		for _, bucket := range buckets {
			var event protocol.ToolTelemetryV1
			if json.Unmarshal(bucket.ToolTelemetry, &event) != nil {
				continue
			}
			runs[bucket.TaskID].observed = true
			clis[event.CLI] = true
			if !matchToolTelemetry(kind, event) {
				continue
			}
			count := bucket.Count
			totals.add(event, count)
			day := bucket.Day.Time.Format(time.DateOnly)
			if days[day] == nil {
				days[day] = &toolTelemetryTotals{}
			}
			days[day].add(event, count)
			for _, permission := range toolTelemetryPermissions(event) {
				result.Permissions[permission] += count
			}
			if event.Failed != nil && *event.Failed {
				key := event.FailureKind
				if event.ExitCode != nil && *event.ExitCode != 0 && key != "declined" {
					key = "exit:" + strconv.Itoa(int(*event.ExitCode))
				}
				if key == "" {
					key = "failed"
				}
				result.Errors[key] += count
			}
		}

		recent, err := h.Queries.ListRecentToolTelemetry(ctx, db.ListRecentToolTelemetryParams{
			TaskIds: taskIDs, SinceTime: params.SinceTime, UntilTime: params.UntilTime, Cli: cli, Kind: kind,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load recent tool telemetry")
			return
		}
		for _, row := range recent {
			var event protocol.ToolTelemetryV1
			if json.Unmarshal(row.ToolTelemetry, &event) != nil {
				continue
			}
			run := runs[row.TaskID].row
			task := run.AgentTaskQueue
			result.Recent = append(result.Recent, toolTelemetryDetail{
				ID: uuidToString(row.ID), TaskID: uuidToString(row.TaskID),
				AgentID: uuidToString(task.AgentID), AgentName: run.AgentName,
				RuntimeID: uuidToString(task.RuntimeID), IssueID: uuidToString(task.IssueID),
				Status: task.Status, CreatedAt: row.CreatedAt.Time, ToolTelemetryV1: event,
			})
		}
	}

	byMachine := map[string]*toolTelemetryCoverage{}
	byAgent := map[string]toolTelemetryDimension{}
	for _, run := range runs {
		task := run.row.AgentTaskQueue
		// The runtime's configured provider is only a hint for runs with no
		// matching evidence. It cannot supply an outcome for legacy daemons.
		if cli != "" && !run.observed && cli != run.row.RuntimeProvider {
			continue
		}
		runtimeID, agentID := uuidToString(task.RuntimeID), uuidToString(task.AgentID)
		key := run.row.MachineKey
		if byMachine[key] == nil {
			byMachine[key] = &toolTelemetryCoverage{}
		}
		machine := byMachine[key]
		if runtimeID != "" && !slices.Contains(machine.RuntimeIDs, runtimeID) {
			machine.RuntimeIDs = append(machine.RuntimeIDs, runtimeID)
		}
		byAgent[agentID] = toolTelemetryDimension{ID: agentID, Name: run.row.AgentName}
		machine.addRun(run)
		result.Coverage.addRun(run)
	}
	for _, machine := range byMachine {
		slices.Sort(machine.RuntimeIDs)
		if len(machine.RuntimeIDs) > 0 {
			// The representative is a runtime ID already visible through a run.
			// The daemon registration ID stays on the server.
			machine.ID = machine.RuntimeIDs[0]
		}
		result.Machines = append(result.Machines, *machine)
	}
	for _, dimension := range byAgent {
		result.Agents = append(result.Agents, dimension)
	}
	for knownCLI := range clis {
		result.CLIs = append(result.CLIs, knownCLI)
	}
	slices.SortFunc(result.Machines, func(a, b toolTelemetryCoverage) int {
		return cmp.Compare(a.ID, b.ID)
	})
	slices.SortFunc(result.Agents, func(a, b toolTelemetryDimension) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	slices.Sort(result.CLIs)
	if result.Coverage.ObservedRuns > 0 {
		result.Totals = totals
		firstDay := time.Date(since.Year(), since.Month(), since.Day(), 0, 0, 0, 0, time.UTC)
		for day := firstDay; day.Before(until); day = day.AddDate(0, 0, 1) {
			label := day.Format(time.DateOnly)
			bucket := toolTelemetryDay{Day: label}
			if counts := days[label]; counts != nil {
				bucket.toolTelemetryTotals = *counts
			}
			result.Trend = append(result.Trend, bucket)
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func (c *toolTelemetryCoverage) addRun(run *toolTelemetryRun) {
	c.Runs++
	if run.observed {
		c.ObservedRuns++
	}
	if run.reported {
		c.DropReportRuns++
		c.BufferDropped += run.buffer
		c.UploadDropped += run.upload
	}
}

func toolTelemetryPermissions(event protocol.ToolTelemetryV1) []string {
	if event.FailureKind == "declined" && !slices.Contains(event.Permissions, "tool_denied") {
		return append(slices.Clone(event.Permissions), "tool_denied")
	}
	return event.Permissions
}

func matchToolTelemetry(kind string, event protocol.ToolTelemetryV1) bool {
	switch kind {
	case "":
		return true
	case "permission":
		return len(toolTelemetryPermissions(event)) > 0
	case "failed":
		return event.Failed != nil && *event.Failed
	case "declined":
		return event.FailureKind == kind
	case "nonzero_exit":
		return event.ExitCode != nil && *event.ExitCode != 0
	default:
		return slices.Contains(toolTelemetryPermissions(event), kind)
	}
}

func (t *toolTelemetryTotals) add(event protocol.ToolTelemetryV1, count int64) {
	t.Calls += count
	failed := event.Failed != nil && *event.Failed
	denied := len(toolTelemetryPermissions(event)) > 0
	if failed || denied {
		t.Incidents += count
	}
	if event.Failed == nil {
		t.UnknownOutcomes += count
	}
	if failed {
		t.Failures += count
	}
	if denied {
		t.PermissionCalls += count
	}
	if event.ExitCode != nil && *event.ExitCode != 0 {
		t.NonzeroExits += count
	}
}

// GetToolTelemetryRun supplies the existing transcript viewer with the
// identity and timestamps for a deep link, without returning task context.
func (h *Handler) GetToolTelemetryRun(w http.ResponseWriter, r *http.Request) {
	task, ok := h.loadTaskForUser(w, r)
	if !ok {
		return
	}
	agentName := ""
	wsID := middleware.WorkspaceIDFromContext(r.Context())
	actorType, actorID := h.resolveActor(r, requestUserID(r), wsID)
	if record, err := h.Queries.GetAgent(r.Context(), task.AgentID); err == nil &&
		h.canAccessPrivateAgent(r.Context(), record, actorType, actorID, wsID) {
		agentName = record.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": uuidToString(task.ID), "agent_id": uuidToString(task.AgentID),
		"runtime_id": uuidToString(task.RuntimeID), "issue_id": uuidToString(task.IssueID),
		"agent_name": agentName, "status": task.Status, "priority": task.Priority,
		"created_at": task.CreatedAt, "dispatched_at": task.DispatchedAt,
		"started_at": task.StartedAt, "completed_at": task.CompletedAt,
		"transcript_purged_at": task.TranscriptPurgedAt,
		"transcript_purged_by": uuidToString(task.TranscriptPurgedBy),
	})
}
