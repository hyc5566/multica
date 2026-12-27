package daemon

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/pkg/agent"
)

func quotaUsage(provider string, value float64) agent.ProviderUsage {
	return agent.ProviderUsage{
		Provider: provider, Status: "available", Source: "official", ObservedAt: time.Now().UTC(),
		Windows: []agent.ProviderUsageWindow{{ID: "five_hour", Label: "5 hour", UsedPercent: &value, Unit: "percent"}},
	}
}

func quotaTestDaemon(probe func(context.Context, string, agent.Command) agent.ProviderUsage) *Daemon {
	return &Daemon{
		taskQuotaCache:    make(map[string]taskQuotaCachedObservation),
		taskQuotaInflight: make(map[string]*taskQuotaProbeCall),
		taskQuotaProbeFn:  probe,
	}
}

func TestObserveTaskQuotaCachesByProviderAccount(t *testing.T) {
	var calls atomic.Int32
	d := quotaTestDaemon(func(ctx context.Context, provider string, _ agent.Command) agent.ProviderUsage {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > taskQuotaProbeTimeout {
			t.Error("task checkpoint must have a short probe deadline")
		}
		calls.Add(1)
		return quotaUsage(provider, 12)
	})
	rt := Runtime{Provider: "codex"}
	first := d.observeTaskQuota(context.Background(), rt, "codex")
	second := d.observeTaskQuota(context.Background(), rt, "codex")
	if first.state != "fresh" || second.state != "cached" || calls.Load() != 1 {
		t.Fatalf("states=(%q,%q), calls=%d", first.state, second.state, calls.Load())
	}
}

func TestObserveTaskQuotaSingleflight(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	d := quotaTestDaemon(func(_ context.Context, provider string, _ agent.Command) agent.ProviderUsage {
		calls.Add(1)
		<-release
		return quotaUsage(provider, 25)
	})
	const count = 8
	start := make(chan struct{})
	results := make(chan taskQuotaProbeResult, count)
	var wg sync.WaitGroup
	for range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- d.observeTaskQuota(context.Background(), Runtime{ProfileID: "shared"}, "claude")
		}()
	}
	close(start)
	deadline := time.Now().Add(time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(release)
	wg.Wait()
	close(results)
	if calls.Load() != 1 {
		t.Fatalf("probe calls=%d, want 1", calls.Load())
	}
	for result := range results {
		if result.snapshot.Status != "available" {
			t.Fatalf("result status=%q", result.snapshot.Status)
		}
	}
}

func TestObserveTaskQuotaFallsBackToStaleGoodSnapshot(t *testing.T) {
	d := quotaTestDaemon(func(_ context.Context, provider string, _ agent.Command) agent.ProviderUsage {
		return agent.ProviderUsage{Provider: provider, Status: "rate_limited", Source: "unavailable", ObservedAt: time.Now().UTC()}
	})
	key := taskQuotaProbeKey(Runtime{}, "antigravity")
	d.taskQuotaCache[key] = taskQuotaCachedObservation{
		snapshot: quotaUsage("antigravity", 40),
		cachedAt: time.Now().Add(-time.Minute),
	}
	result := d.observeTaskQuota(context.Background(), Runtime{}, "antigravity")
	if result.state != "stale_cache" || result.snapshot.Status != "available" ||
		result.reportSnapshot.Status != "rate_limited" || result.errorCode != "rate_limited" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestObserveTaskQuotaUnsupportedProviderDoesNotProbe(t *testing.T) {
	d := quotaTestDaemon(func(context.Context, string, agent.Command) agent.ProviderUsage {
		t.Fatal("unsupported provider must not be probed")
		return agent.ProviderUsage{}
	})
	result := d.observeTaskQuota(context.Background(), Runtime{}, "kimi")
	if result.state != "unsupported" || result.errorCode != "unsupported" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestScheduledProviderUsageSharesTaskCoordinator(t *testing.T) {
	var calls atomic.Int32
	reported := make(chan agent.ProviderUsage, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProviderUsage agent.ProviderUsage `json:"provider_usage"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode report: %v", err)
		}
		reported <- body.ProviderUsage
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	d := quotaTestDaemon(func(ctx context.Context, provider string, _ agent.Command) agent.ProviderUsage {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) < 20*time.Second {
			t.Error("scheduled refresh must allow the full provider probe budget")
		}
		calls.Add(1)
		return quotaUsage(provider, 31)
	})
	d.client = NewClient(srv.URL)
	d.logger = slog.Default()
	rt := Runtime{ID: "runtime-1", Provider: "codex"}
	d.handleProviderUsage(context.Background(), rt, "request-1")
	if got := <-reported; got.Status != "available" {
		t.Fatalf("scheduled report status=%q", got.Status)
	}
	result := d.observeTaskQuota(context.Background(), rt, "codex")
	if calls.Load() != 1 || result.state != "cached" {
		t.Fatalf("calls=%d state=%q, want shared cached observation", calls.Load(), result.state)
	}
}

func TestTaskQuotaJoiningLongRefreshKeepsShortDeadlineAndStaleCache(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan taskQuotaProbeResult, 1)
	d := quotaTestDaemon(func(ctx context.Context, provider string, _ agent.Command) agent.ProviderUsage {
		close(started)
		select {
		case <-release:
			return quotaUsage(provider, 35)
		case <-ctx.Done():
			return agent.ProviderUsage{Provider: provider, Status: "error"}
		}
	})
	rt := Runtime{Provider: "codex"}
	key := taskQuotaProbeKey(rt, rt.Provider)
	d.taskQuotaCache[key] = taskQuotaCachedObservation{
		snapshot: quotaUsage(rt.Provider, 20), cachedAt: time.Now().Add(-time.Minute),
	}
	go func() {
		finished <- d.observeProviderQuota(context.Background(), rt, rt.Provider)
	}()
	<-started
	// A larger parent deadline catches a task waiter that accidentally inherits
	// the long refresh budget, while bounding the regression's failure time.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := d.observeTaskQuota(ctx, rt, rt.Provider)
	parentErr := ctx.Err()
	close(release)
	refreshed := <-finished
	if parentErr != nil {
		t.Error("task waited for its parent deadline instead of its three-second budget")
	}
	if result.state != "stale_cache" || result.errorCode != "timeout" ||
		result.snapshot.Status != "available" || result.reportSnapshot.Status != "error" {
		t.Fatalf("unexpected task result: %+v", result)
	}
	if refreshed.state != "fresh" || refreshed.snapshot.Status != "available" {
		t.Fatalf("task timeout canceled the independent refresh: %+v", refreshed)
	}
	if cached := d.observeTaskQuota(context.Background(), rt, rt.Provider); cached.state != "cached" ||
		*cached.snapshot.Windows[0].UsedPercent != 35 {
		t.Fatalf("refresh did not update shared cache: %+v", cached)
	}
}

func TestAntigravityQuotaUsesTheRuntimesOwnCommand(t *testing.T) {
	builtin := filepath.Join(t.TempDir(), "agy")
	if err := os.WriteFile(builtin, []byte("#!/bin/sh\nexit 9\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	custom := Runtime{ID: "rt-custom", Provider: "antigravity", ProfileID: "profile-1"}
	for _, tc := range []struct {
		name     string
		rt       Runtime
		agents   map[string]AgentEntry
		specs    map[string]profileLaunchSpec
		wantPath string
	}{
		{name: "built-in", rt: Runtime{ID: "rt-1", Provider: "antigravity"}, agents: map[string]AgentEntry{"antigravity": {Path: builtin}}, wantPath: builtin},
		{name: "not registered", rt: Runtime{ID: "rt-1", Provider: "antigravity"}},
		{name: "custom profile", rt: custom, agents: map[string]AgentEntry{"antigravity": {Path: builtin}},
			specs: map[string]profileLaunchSpec{"profile-1": {path: "/opt/custom/agy"}}, wantPath: "/opt/custom/agy"},
		{name: "custom profile never falls back to built-in", rt: custom, agents: map[string]AgentEntry{"antigravity": {Path: builtin}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got agent.Command
			d := quotaTestDaemon(func(_ context.Context, provider string, cmd agent.Command) agent.ProviderUsage {
				got = cmd
				return quotaUsage(provider, 38)
			})
			d.logger = slog.Default()
			d.cfg.Agents = tc.agents
			d.runtimeIndex = map[string]Runtime{tc.rt.ID: tc.rt}
			d.profileLaunchSpecs = tc.specs
			d.observeProviderQuota(context.Background(), tc.rt, tc.rt.Provider)
			if got.Path != tc.wantPath {
				t.Fatalf("probe command = %q, want %q", got.Path, tc.wantPath)
			}
		})
	}
}

func TestAntigravityTaskCheckpointAllowsTheCLIToAnswer(t *testing.T) {
	var budget time.Duration
	d := quotaTestDaemon(func(ctx context.Context, provider string, _ agent.Command) agent.ProviderUsage {
		if deadline, ok := ctx.Deadline(); ok {
			budget = time.Until(deadline)
		}
		return quotaUsage(provider, 12)
	})
	d.observeTaskQuota(context.Background(), Runtime{Provider: "antigravity"}, "antigravity")
	if budget <= taskQuotaProbeTimeout || budget > antigravityTaskQuotaProbeTimeout {
		t.Fatalf("checkpoint budget = %v, want above %v and at most %v", budget, taskQuotaProbeTimeout, antigravityTaskQuotaProbeTimeout)
	}
}
