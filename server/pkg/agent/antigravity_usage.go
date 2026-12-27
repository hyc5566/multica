package agent

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"time"
)

// Antigravity quota comes only from the official `agy usage --output-format
// json` command. The CLI owns sign-in and token renewal; nothing here reads
// its credentials or calls Google directly.

const (
	antigravityGroupModelsPrefix = "Models within this group:"
	antigravityMaxGroupModels    = 32
)

// antigravitySharedBuckets are the 5-hour and weekly windows agy publishes for
// the Gemini and the Claude/GPT groups. A snapshot missing any is partial.
var antigravitySharedBuckets = []string{"gemini-5h", "gemini-weekly", "3p-5h", "3p-weekly"}

// antigravityUsageDisabled holds commands whose `usage` output showed (or, when
// truncated, may have hidden) a model turn. Every quota reader shares it, so
// none of them runs such a command again until the daemon restarts.
var antigravityUsageDisabled sync.Map

type antigravityUsageOutput struct {
	stdout []byte
	stderr []byte
	// runErr is the command's own failure. Callers check stdout first, because
	// a non-zero exit can still carry a usable report.
	runErr error
}

func antigravityRanModelTurn(envelopes []antigravityEnvelope) bool {
	for _, env := range envelopes {
		if env.NumTurns > 0 || strings.TrimSpace(env.ConversationID) != "" || len(env.DeniedActions) > 0 {
			return true
		}
	}
	return false
}

// runAntigravityUsage runs `agy usage --output-format json` for every quota
// reader. It returns ErrRateLimitProbePermanentSkip when the installed version
// lacks the read-only subcommand, or when the output cannot be proven to be
// free of model turns.
func runAntigravityUsage(ctx context.Context, cmd Command) (antigravityUsageOutput, error) {
	key := cmd.cacheKey()
	if _, disabled := antigravityUsageDisabled.Load(key); disabled {
		return antigravityUsageOutput{}, ErrRateLimitProbePermanentSkip
	}
	probeCtx, cancel := context.WithTimeout(ctx, antigravityVersionTimeout+antigravityUsageTimeout)
	defer cancel()
	probeCmd, miseEnv, cleanup, err := prepareProbeCommand(probeCtx, cmd, "agy")
	if err != nil {
		return antigravityUsageOutput{}, err
	}
	defer cleanup()

	baseEnv := append(os.Environ(), miseEnv...)
	env := append(antigravityMissingDefaults(baseEnv), miseEnv...)
	verOut, _, err := runProbeCommand(probeCtx, antigravityVersionTimeout, env, probeCmd, "--version")
	if err != nil {
		return antigravityUsageOutput{}, err
	}
	// Require >= 1.5.22 so background probing only ever uses the dedicated
	// read-only `agy usage` subcommand and never risks sending `-p /usage` as a
	// billed prompt when a wrapper or config disables slash commands.
	if !semverAtLeast(strings.TrimSpace(string(verOut)), 1, 5, 22) {
		return antigravityUsageOutput{}, ErrRateLimitProbePermanentSkip
	}
	stdout, stderr, runErr := runProbeCommand(probeCtx, antigravityUsageTimeout, env, probeCmd, "usage", "--output-format", "json")
	// Truncated stdout may have dropped trailing billed-turn evidence, so an
	// overflow fails closed exactly like the evidence itself.
	if errors.Is(runErr, errProbeOutputOverflow) || antigravityRanModelTurn(decodeAntigravityEnvelopes(stdout)) {
		antigravityUsageDisabled.Store(key, struct{}{})
		return antigravityUsageOutput{}, ErrRateLimitProbePermanentSkip
	}
	return antigravityUsageOutput{stdout: stdout, stderr: stderr, runErr: runErr}, nil
}

// probeAntigravityProviderUsage reads the account quota for the agent usage
// card and task quota checkpoints.
func probeAntigravityProviderUsage(ctx context.Context, cmd Command) ProviderUsage {
	now := time.Now().UTC()
	failed := func(status, message string) ProviderUsage {
		return ProviderUsage{
			Provider:   "antigravity",
			Status:     status,
			Source:     "unavailable",
			ObservedAt: now,
			Message:    message,
		}
	}
	if strings.TrimSpace(cmd.Path) == "" {
		return failed("unavailable", "No Antigravity CLI is registered for this runtime.")
	}
	out, err := runAntigravityUsage(ctx, cmd)
	if errors.Is(err, ErrRateLimitProbePermanentSkip) {
		return failed("unavailable", "This Antigravity CLI does not support read-only usage queries.")
	}
	if err != nil {
		return failed("error", "The Antigravity CLI usage query could not run.")
	}
	groups, reported := antigravityUsageGroups(out.stdout)
	if !reported {
		if out.runErr != nil && strings.Contains(strings.ToLower(string(out.stderr)), "sign in") {
			return failed("auth_required", "The Antigravity CLI is not signed in on this machine.")
		}
		return failed("error", "The Antigravity CLI returned no usage report.")
	}
	windows, complete, ok := antigravityUsageWindows(groups)
	if !ok {
		return failed("error", "The Antigravity CLI returned an invalid usage report.")
	}
	status := "available"
	if !complete {
		status = "partial"
	}
	return ProviderUsage{
		Provider:   "antigravity",
		Status:     status,
		Source:     "official",
		Windows:    windows,
		ObservedAt: time.Now().UTC(),
	}
}

func antigravityUsageGroups(stdout []byte) ([]antigravityRawGroup, bool) {
	for _, env := range decodeAntigravityEnvelopes(stdout) {
		if env.Status == "SUCCESS" && env.Command != nil && env.Command.Name == "usage" && env.Command.Data != nil {
			return env.Command.Data.Groups, true
		}
	}
	return nil, false
}

// antigravityUsageWindows maps every reported bucket to one window, keeping the
// CLI's own IDs, groups and order. A bucket without a usable fraction stays in
// the list with no percentage. ok is false when no bucket was reported or a
// bucket cannot be identified.
func antigravityUsageWindows(groups []antigravityRawGroup) (windows []ProviderUsageWindow, complete, ok bool) {
	seen := make(map[string]bool)
	complete = true
	for _, group := range groups {
		groupName := strings.TrimSpace(group.Name)
		models := antigravityGroupModels(group.Description)
		for _, bucket := range group.Buckets {
			id := strings.TrimSpace(bucket.ID)
			if id == "" || seen[id] {
				return nil, false, false
			}
			seen[id] = true
			label := strings.TrimSpace(bucket.Name)
			if label == "" {
				label = id
			}
			window := ProviderUsageWindow{
				ID:       id,
				Group:    groupName,
				Label:    label,
				ResetsAt: parseFlexibleTimestamp(bucket.ResetTime),
				Unit:     "percent",
				Models:   models,
			}
			if _, minutes := antigravityWindowKindAndMinutes(bucket.Window); minutes > 0 {
				window.WindowDurationMins = &minutes
			}
			if fraction := bucket.RemainingFraction; !bucket.Disabled && fraction != nil && *fraction >= 0 && *fraction <= 1 {
				remaining := *fraction * 100
				used := 100 - remaining
				window.RemainingPercent, window.UsedPercent = &remaining, &used
			}
			if window.UsedPercent == nil || window.WindowDurationMins == nil {
				complete = false
			}
			windows = append(windows, window)
		}
	}
	for _, id := range antigravitySharedBuckets {
		if !seen[id] {
			complete = false
		}
	}
	return windows, complete, len(windows) > 0
}

// antigravityGroupModels reads the explicit member list some groups publish.
// Any other description is a plan note, not a list of models.
func antigravityGroupModels(description string) []string {
	list, found := strings.CutPrefix(strings.TrimSpace(description), antigravityGroupModelsPrefix)
	if !found {
		return nil
	}
	var models []string
	for _, name := range strings.Split(list, ",") {
		if name = strings.TrimSpace(name); name != "" && len(models) < antigravityMaxGroupModels {
			models = append(models, name)
		}
	}
	return models
}
