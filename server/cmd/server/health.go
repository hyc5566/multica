package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/multica-ai/multica/server/internal/migrations"
)

// Count each required migration once, even if both ledger names are present.
const readinessQuery = `
	SELECT COUNT(*)
	FROM unnest($1::text[], $2::text[]) AS required(version, ledger_alias)
	WHERE EXISTS (
		SELECT 1 FROM schema_migrations AS applied
		WHERE applied.version IN (required.version, NULLIF(required.ledger_alias, ''))
	)
`

const readinessCacheTTL = 3 * time.Second

type readinessDB interface {
	Ping(ctx context.Context) error
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type serverHealth struct {
	db                 readinessDB
	requiredMigrations []string
	initErr            error
	cacheTTL           time.Duration
	refreshMu          sync.Mutex
	cache              atomic.Pointer[cachedReadiness]
	// startedAt and pid identify the process answering /health. A 200 alone
	// only proves something is listening on the port: when a restart fails to
	// bind, the previous instance keeps serving and every readiness check
	// still passes, so a caller can configure or test the wrong build without
	// any visible error. Local tooling compares started_at against its own
	// launch time to prove the answer came from the process it just started.
	startedAt time.Time
	pid       int
}

type cachedReadiness struct {
	response   readinessResponse
	statusCode int
	expiresAt  time.Time
}

type liveResponse struct {
	Status    string `json:"status"`
	PID       int    `json:"pid,omitempty"`
	Commit    string `json:"commit,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
}

type readinessResponse struct {
	Status string          `json:"status"`
	Checks readinessChecks `json:"checks"`
}

type readinessChecks struct {
	DB         string `json:"db"`
	Migrations string `json:"migrations"`
}

func newServerHealth(pool *pgxpool.Pool) *serverHealth {
	requiredMigrations, err := migrations.AllVersions()
	return &serverHealth{
		db:                 pool,
		requiredMigrations: requiredMigrations,
		initErr:            err,
		cacheTTL:           readinessCacheTTL,
		startedAt:          time.Now().UTC(),
		pid:                os.Getpid(),
	}
}

func (h *serverHealth) liveHandler(w http.ResponseWriter, _ *http.Request) {
	resp := liveResponse{Status: "ok", PID: h.pid, Commit: commit}
	if !h.startedAt.IsZero() {
		resp.StartedAt = h.startedAt.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *serverHealth) readyHandler(w http.ResponseWriter, r *http.Request) {
	resp, status := h.readiness(r.Context())
	writeJSON(w, status, resp)
}

func (h *serverHealth) readiness(parent context.Context) (readinessResponse, int) {
	if h.cacheTTL <= 0 {
		return h.computeReadiness(parent)
	}

	now := time.Now()
	if cached := h.loadCachedReadiness(now); cached != nil {
		return cached.response, cached.statusCode
	}

	h.refreshMu.Lock()
	defer h.refreshMu.Unlock()

	now = time.Now()
	if cached := h.loadCachedReadiness(now); cached != nil {
		return cached.response, cached.statusCode
	}

	resp, status := h.computeReadiness(parent)
	h.cache.Store(&cachedReadiness{
		response:   resp,
		statusCode: status,
		expiresAt:  now.Add(h.cacheTTL),
	})
	return resp, status
}

func (h *serverHealth) loadCachedReadiness(now time.Time) *cachedReadiness {
	cached := h.cache.Load()
	if cached == nil || !now.Before(cached.expiresAt) {
		return nil
	}
	return cached
}

func (h *serverHealth) computeReadiness(parent context.Context) (readinessResponse, int) {
	resp := readinessResponse{
		Status: "ok",
		Checks: readinessChecks{
			DB:         "ok",
			Migrations: "ok",
		},
	}

	if h.db == nil {
		resp.Status = "not_ready"
		resp.Checks.DB = "error"
		resp.Checks.Migrations = "unknown"
		return resp, http.StatusServiceUnavailable
	}

	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()

	if err := h.db.Ping(ctx); err != nil {
		resp.Status = "not_ready"
		resp.Checks.DB = "error"
		resp.Checks.Migrations = "unknown"
		return resp, http.StatusServiceUnavailable
	}

	if h.initErr != nil || len(h.requiredMigrations) == 0 {
		resp.Status = "not_ready"
		resp.Checks.Migrations = "error"
		return resp, http.StatusServiceUnavailable
	}

	aliases := make([]string, len(h.requiredMigrations))
	for i, version := range h.requiredMigrations {
		aliases[i] = migrations.LedgerAlias(version)
	}
	var appliedCount int
	if err := h.db.QueryRow(ctx, readinessQuery, h.requiredMigrations, aliases).Scan(&appliedCount); err != nil {
		resp.Status = "not_ready"
		resp.Checks.Migrations = "error"
		return resp, http.StatusServiceUnavailable
	}

	if appliedCount != len(h.requiredMigrations) {
		resp.Status = "not_ready"
		resp.Checks.Migrations = "out_of_date"
		return resp, http.StatusServiceUnavailable
	}

	return resp, http.StatusOK
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	// Buffer the payload so we can emit an accurate Content-Length; encoding
	// straight into the ResponseWriter after WriteHeader would force chunked
	// transfer encoding and drop the header.
	body, err := json.Marshal(v)
	if err != nil {
		body = []byte(`{"error":"failed to encode response"}`)
		status = http.StatusInternalServerError
	}
	body = append(body, '\n')
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
