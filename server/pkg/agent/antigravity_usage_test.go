package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// Shape of `agy usage --output-format json` in agy 1.6.2.
const antigravityUsageFixture = `{
	"conversation_id": "", "status": "SUCCESS", "num_turns": 0,
	"command": {"name": "usage", "data": {"groups": [
		{"name": "Gemini Models", "description": "Models within this group: Gemini Neon, Gemini Carbon", "buckets": [
			{"id": "gemini-weekly", "name": "Weekly Limit Remaining", "window": "weekly", "remaining_fraction": 0.75, "reset_time": "2026-12-27T00:30:14Z"},
			{"id": "gemini-5h", "name": "Five Hour Limit Remaining", "window": "5h", "remaining_fraction": 0.5, "reset_time": "2026-12-22T21:04:54Z"}
		]},
		{"name": "Claude and GPT models", "description": "Models within this group: Claude Opus 5.5", "buckets": [
			{"id": "3p-weekly", "name": "Weekly Limit Remaining", "window": "weekly", "remaining_fraction": 1},
			{"id": "3p-5h", "name": "Five Hour Limit Remaining", "window": "5h", "remaining_fraction": 1}
		]}
	]}}
}`

// fakeAgy prints version and answers `usage --output-format json` with body.
// Each usage call appends its AGY_CLI_DISABLE_AUTO_UPDATE value to the log.
func fakeAgy(t *testing.T, version, usageBody string) (path, usageLog string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script test")
	}
	path = filepath.Join(t.TempDir(), "agy")
	usageLog = filepath.Join(t.TempDir(), "usage.log")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo '" + version + "'; exit 0; fi\n" +
		"[ \"$*\" = 'usage --output-format json' ] || exit 9\n" +
		"echo \"$AGY_CLI_DISABLE_AUTO_UPDATE\" >> '" + usageLog + "'\n" + usageBody + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, usageLog
}

func printJSON(body string) string {
	return "cat <<'JSON'\n" + body + "\nJSON"
}

func usageCalls(t *testing.T, log string) []string {
	t.Helper()
	raw, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Fields(string(raw))
}

func TestProbeProviderUsageAntigravityReportsOfficialWindows(t *testing.T) {
	path, log := fakeAgy(t, "1.6.2", printJSON(antigravityUsageFixture))
	usage := ProbeProviderUsage(context.Background(), "antigravity", NewCommand(path, nil))
	if usage.Provider != "antigravity" || usage.Status != "available" || usage.Source != "official" || usage.ObservedAt.IsZero() {
		t.Fatalf("usage = %+v", usage)
	}
	type row struct {
		id, group       string
		remaining, used float64
		minutes         int64
		resets          string
		models          string
	}
	var got []row
	for _, w := range usage.Windows {
		r := row{id: w.ID, group: w.Group, remaining: *w.RemainingPercent, used: *w.UsedPercent, minutes: *w.WindowDurationMins, models: strings.Join(w.Models, "|")}
		if w.ResetsAt != nil {
			r.resets = w.ResetsAt.Format(time.RFC3339)
		}
		got = append(got, r)
	}
	want := []row{
		{"gemini-weekly", "Gemini Models", 75, 25, 10080, "2026-12-27T00:30:14Z", "Gemini Neon|Gemini Carbon"},
		{"gemini-5h", "Gemini Models", 50, 50, 300, "2026-12-22T21:04:54Z", "Gemini Neon|Gemini Carbon"},
		{"3p-weekly", "Claude and GPT models", 100, 0, 10080, "", "Claude Opus 5.5"},
		{"3p-5h", "Claude and GPT models", 100, 0, 300, "", "Claude Opus 5.5"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("windows = %+v, want %+v", got, want)
	}
	if calls := usageCalls(t, log); !reflect.DeepEqual(calls, []string{"true"}) {
		t.Fatalf("usage calls (auto-update flag) = %q, want one with updates disabled", calls)
	}
	// The report leaves through the same normalized JSON the server validates.
	raw, err := json.Marshal(usage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseProviderUsageProbe(raw, "antigravity"); err != nil {
		t.Fatalf("normalized report is invalid: %v", err)
	}
}

func TestAntigravityUsageWindowsKeepsUnknownValuesUnknown(t *testing.T) {
	fraction := func(v float64) *float64 { return &v }
	for name, bucket := range map[string]antigravityRawBucket{
		"missing":  {ID: "gemini-5h", Window: "5h"},
		"disabled": {ID: "gemini-5h", Window: "5h", RemainingFraction: fraction(0.5), Disabled: true},
		"negative": {ID: "gemini-5h", Window: "5h", RemainingFraction: fraction(-0.1)},
		"over one": {ID: "gemini-5h", Window: "5h", RemainingFraction: fraction(1.1)},
	} {
		t.Run(name, func(t *testing.T) {
			windows, complete, ok := antigravityUsageWindows([]antigravityRawGroup{{Name: "Gemini Models", Buckets: []antigravityRawBucket{bucket}}})
			if !ok || complete || len(windows) != 1 {
				t.Fatalf("windows=%+v complete=%v ok=%v", windows, complete, ok)
			}
			if w := windows[0]; w.UsedPercent != nil || w.RemainingPercent != nil || *w.WindowDurationMins != 300 {
				t.Fatalf("unusable value became a percentage: %+v", w)
			}
		})
	}
}

func TestAntigravityUsageWindowsKeepsOtherGroupsAsReported(t *testing.T) {
	remaining := 0.6
	windows, complete, ok := antigravityUsageWindows([]antigravityRawGroup{{
		Name:        "Gemini 4 Argon",
		Description: "Included with your plan, separate from other models",
		Buckets: []antigravityRawBucket{
			{ID: "gemini-argon-wtu-weekly", Window: "weekly", RemainingFraction: &remaining},
			{ID: "new-window", Name: "New", Window: "daily", RemainingFraction: &remaining},
		},
	}})
	if !ok || complete || len(windows) != 2 {
		t.Fatalf("windows=%+v complete=%v ok=%v", windows, complete, ok)
	}
	argon, unknown := windows[0], windows[1]
	if argon.Group != "Gemini 4 Argon" || argon.Label != "gemini-argon-wtu-weekly" || *argon.WindowDurationMins != 10080 ||
		*argon.RemainingPercent != 60 || argon.Models != nil {
		t.Fatalf("argon = %+v", argon)
	}
	if unknown.WindowDurationMins != nil || *unknown.RemainingPercent != 60 {
		t.Fatalf("unknown window length must stay unset: %+v", unknown)
	}
	for name, groups := range map[string][]antigravityRawGroup{
		"no buckets":   {{Name: "Gemini Models"}},
		"no id":        {{Buckets: []antigravityRawBucket{{Window: "5h"}}}},
		"duplicate id": {{Buckets: []antigravityRawBucket{{ID: "same"}, {ID: "same"}}}},
	} {
		if windows, _, ok := antigravityUsageWindows(groups); ok {
			t.Fatalf("%s accepted: %+v", name, windows)
		}
	}
}

func TestProbeProviderUsageAntigravityFailures(t *testing.T) {
	for _, tc := range []struct{ name, version, body, want string }{
		{"signed out", "1.6.2", "echo 'Error: Please sign in to view account usage.' >&2; exit 1", "auth_required"},
		{"other failure", "1.6.2", "echo 'Error: network unreachable' >&2; exit 1", "error"},
		{"not json", "1.6.2", "echo hello", "error"},
		{"no groups", "1.6.2", printJSON(`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[]}}}`), "error"},
		{"version without usage command", "1.5.21", printJSON(antigravityUsageFixture), "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, log := fakeAgy(t, tc.version, tc.body)
			usage := ProbeProviderUsage(context.Background(), "antigravity", NewCommand(path, nil))
			if usage.Status != tc.want || usage.Source != "unavailable" || len(usage.Windows) != 0 {
				t.Fatalf("usage = %+v, want status %q without windows", usage, tc.want)
			}
			if strings.Contains(usage.Message, "Error:") {
				t.Fatalf("raw CLI output leaked into the report: %q", usage.Message)
			}
			if tc.want == "unavailable" && len(usageCalls(t, log)) != 0 {
				t.Fatal("an unsupported version must never run usage")
			}
		})
	}
	if usage := ProbeProviderUsage(context.Background(), "antigravity", Command{}); usage.Status != "unavailable" {
		t.Fatalf("a runtime without an executable must not search PATH: %+v", usage)
	}
}

// Once either reader sees a model turn, neither runs the command again.
func TestAntigravityModelTurnDisablesEveryQuotaReader(t *testing.T) {
	turn := printJSON(antigravityUsageFixture + "\n" + `{"status":"SUCCESS","num_turns":1}`)
	overflow := printJSON(antigravityUsageFixture) + "\nhead -c 600000 /dev/zero | tr '\\0' x"
	card := func(path string) bool {
		usage := ProbeProviderUsage(context.Background(), "antigravity", NewCommand(path, nil))
		return usage.Status == "unavailable" && len(usage.Windows) == 0
	}
	quota := func(path string) bool {
		snap, err := ProbeRateLimits(context.Background(), "antigravity", NewCommand(path, nil))
		return snap == nil && errors.Is(err, ErrRateLimitProbePermanentSkip)
	}
	for _, tc := range []struct {
		name, body    string
		first, second func(string) bool
	}{
		{"card then quota", turn, card, quota},
		{"quota then card", turn, quota, card},
		{"truncated output", overflow, card, quota},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, log := fakeAgy(t, "1.6.2", tc.body)
			if !tc.first(path) || !tc.second(path) || !tc.first(path) {
				t.Fatal("quota was reported from output that may include a model turn")
			}
			if calls := usageCalls(t, log); len(calls) != 1 {
				t.Fatalf("usage ran %d times, want 1", len(calls))
			}
		})
	}
}

// Both quota readers must hand agy the environment defaults that task runs get;
// otherwise they could report a different account on a Linux host without a
// keyring.
func TestAntigravityQuotaReadersShareEnvironmentDefaults(t *testing.T) {
	oldGOOS, oldProbe := antigravityGOOS, antigravitySecretServiceAvailable
	t.Cleanup(func() { antigravityGOOS, antigravitySecretServiceAvailable = oldGOOS, oldProbe })
	antigravityGOOS = "linux"
	home := t.TempDir()
	createAntigravityUnifiedTokenFile(t, home)

	readers := map[string]func(*testing.T, Command){
		"card": func(t *testing.T, cmd Command) {
			if usage := ProbeProviderUsage(context.Background(), "antigravity", cmd); len(usage.Windows) == 0 {
				t.Fatalf("usage = %+v", usage)
			}
		},
		"quota": func(t *testing.T, cmd Command) {
			if snap, err := ProbeRateLimits(context.Background(), "antigravity", cmd); err != nil || snap == nil {
				t.Fatalf("snapshot = %+v, %v", snap, err)
			}
		},
	}
	for _, tc := range []struct {
		name       string
		keyring    bool
		explicit   string
		wantUpdate []string
		wantFile   []string
	}{
		{"no keyring", false, "", []string{"true"}, []string{"true"}},
		{"keyring available", true, "", []string{"true"}, nil},
		{"explicit values kept", false, "false", []string{"false"}, []string{"false"}},
	} {
		for reader, read := range readers {
			t.Run(tc.name+"/"+reader, func(t *testing.T) {
				clearAntigravityAutoUpdateEnv(t)
				clearAntigravityForceFileTokenStorageEnv(t)
				t.Setenv("HOME", home)
				if tc.explicit != "" {
					t.Setenv("AGY_CLI_DISABLE_AUTO_UPDATE", tc.explicit)
					t.Setenv(antigravityForceFileTokenStorageKey, tc.explicit)
				}
				antigravitySecretServiceAvailable = func([]string) bool { return tc.keyring }
				record := filepath.Join(t.TempDir(), "agy.jsonl")
				t.Setenv(antigravityHelperEnv, record)

				read(t, NewCommand(os.Args[0], nil))

				invocations := readFakeAntigravityInvocations(t, record)
				if len(invocations) != 2 {
					t.Fatalf("agy ran %d times, want --version and usage", len(invocations))
				}
				for _, inv := range invocations {
					if !slices.Equal(inv.AutoUpdate, tc.wantUpdate) || !slices.Equal(inv.ForceFileTokenStorage, tc.wantFile) {
						t.Errorf("agy %q saw auto-update=%q file storage=%q, want %q and %q", inv.Args, inv.AutoUpdate, inv.ForceFileTokenStorage, tc.wantUpdate, tc.wantFile)
					}
				}
			})
		}
	}
}
