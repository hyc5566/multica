//go:build agentintegration

package agent

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"testing"
	"time"
)

// antigravityUsageTolerance allows for consumption between two queries and for
// agy itself alternating between values about one point apart.
const antigravityUsageTolerance = 2.0

// TestAntigravityRealUsageMatchesOfficialCommand compares the usage card's
// source data and the Quota snapshot with a raw `agy usage` call, window by
// window. It reads the signed-in account's quota but runs no model turn.
func TestAntigravityRealUsageMatchesOfficialCommand(t *testing.T) {
	requireRealAgentSmoke(t)
	path, err := exec.LookPath("agy")
	if err != nil {
		t.Skipf("agy is not installed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// Decode independently of the production parser, but keep the environment
	// every agy process gets, so both sides read the same signed-in account.
	cmd := exec.CommandContext(ctx, path, "usage", "--output-format", "json")
	cmd.Env = antigravityEnv(os.Environ())
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("agy usage failed: %v", err)
	}
	var official struct {
		Command struct {
			Data struct {
				Groups []struct {
					Name    string `json:"name"`
					Buckets []struct {
						ID        string   `json:"id"`
						Name      string   `json:"name"`
						Remaining *float64 `json:"remaining_fraction"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if err := json.Unmarshal(raw, &official); err != nil {
		t.Fatalf("decode agy usage: %v", err)
	}

	card := ProbeProviderUsage(ctx, "antigravity", NewCommand(path, nil))
	quota, err := ProbeRateLimits(ctx, "antigravity", NewCommand(path, nil))
	if err != nil || quota == nil {
		t.Fatalf("Quota snapshot = %+v, %v", quota, err)
	}
	cardRemaining := map[string]*float64{}
	for _, w := range card.Windows {
		cardRemaining[w.ID] = w.RemainingPercent
	}
	quotaRemaining := map[string]float64{}
	for _, w := range quota.Windows {
		quotaRemaining[w.Label] = 100 - *w.UsedPercent
	}

	compared, consumed := 0, false
	for _, group := range official.Command.Data.Groups {
		for _, bucket := range group.Buckets {
			compared++
			got, listed := cardRemaining[bucket.ID]
			if !listed {
				t.Errorf("%s: missing from the usage card", bucket.ID)
				continue
			}
			if bucket.Remaining == nil {
				if got != nil {
					t.Errorf("%s: agy reports no value, card shows %.2f", bucket.ID, *got)
				}
				continue
			}
			want := *bucket.Remaining * 100
			label := group.Name + " · " + bucket.Name
			bar, shown := quotaRemaining[label]
			if got == nil || !shown {
				t.Errorf("%s: agy=%.2f, card has value=%v, Quota has window %q=%v", bucket.ID, want, got != nil, label, shown)
				continue
			}
			t.Logf("%-24s agy=%.2f card=%.2f quota=%.2f", bucket.ID, want, *got, bar)
			if math.Abs(*got-want) > antigravityUsageTolerance || math.Abs(bar-want) > antigravityUsageTolerance {
				t.Errorf("%s: values differ by more than %.0f points", bucket.ID, antigravityUsageTolerance)
			}
			consumed = consumed || want < 100
		}
	}
	if compared == 0 || compared != len(card.Windows) {
		t.Fatalf("agy reports %d windows, card has %d", compared, len(card.Windows))
	}
	if !consumed && !t.Failed() {
		t.Skip("NOT VERIFIED: every window is at 100%, so wrong values would look the same; retry after using the account")
	}
}
