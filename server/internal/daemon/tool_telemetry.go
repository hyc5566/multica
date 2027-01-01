package daemon

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/multica-ai/multica/server/internal/cli"
	"github.com/multica-ai/multica/server/pkg/agent"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

var (
	sshDenial     = regexp.MustCompile(`(?im)^(?:[^\s:]+@[^\s:]+: |ssh: )?permission denied \([^)\r\n]*\bpublickey\b[^)\r\n]*\)\.?[ \t\r]*$`)
	fileDenial    = regexp.MustCompile(`(?im)^([^\r\n]+): (?:permission denied|operation not permitted|access is denied|read-only file system)\.?[ \t\r]*$`)
	originShell   = regexp.MustCompile(`^(?:[^\r\n]*[/\\])?(?:sh|bash|zsh|dash|ksh): (?:line [0-9]+: )?(.+)$`)
	curlDenial    = regexp.MustCompile(`(?im)^curl: \(22\) the requested url returned error: (401|403)\b`)
	wgetDenial    = regexp.MustCompile(`(?im)^(?:wget: )?error (401|403): (?:unauthorized|forbidden)\b`)
	gitDenial     = regexp.MustCompile(`(?im)^fatal: unable to access [^\r\n]+: the requested url returned error: (401|403)\b`)
	gitBareDenial = regexp.MustCompile(`(?i)^the requested url returned error: (401|403)\b`)
	ghDenial      = regexp.MustCompile(`(?i)^(?:http[ :]+(401|403)\b|gh: [^\r\n]*?\b(?:http(?: error)?[ :]+|status(?: code)?[ :]+)(401|403)\b)`)
	ghDenialTail  = regexp.MustCompile(`(?i)^gh: [^\r\n]* \(HTTP (401|403)\)$`)
	httpHeader    = regexp.MustCompile(`(?i)^http/[0-9.]+[ \t]+(401|403)\b`)
	readDenial    = regexp.MustCompile(`(?i)^(?:error: |tool error: )?(?:EACCES|EPERM): (?:permission denied|operation not permitted)\b`)
	toolDenial    = regexp.MustCompile(`(?i)^(?:error: |tool error: )?(?:exec command rejected by user|command denied by sandbox|tool use was denied|tool use rejected by user|the user (?:doesn't want to proceed with|rejected) this tool use|permission to use [a-z0-9_.:-]+ (?:was|has been) denied)\b`)
	claudeDenial  = regexp.MustCompile(`(?i)^(?:error: |tool error: )?(?:permission for this tool use was denied|permission for this action was denied by the Claude Code auto mode|permission to use [a-z0-9_.:-]+ with command .+ (?:was|has been) denied|claude requested permissions to .+, but you haven't granted it yet)\b`)
	codexDenial   = regexp.MustCompile(`(?i)^(?:\x60(?s:.*?)\x60 |[^\r\n]* )?rejected: blocked by policy\b`)

	claudeExitLine      = regexp.MustCompile(`^Exit code -?[0-9]+$`)
	antigravityExitLine = regexp.MustCompile(`(?i)^(?:command )?exited with code -?[0-9]+[.:]?$`)
)

func toolResultData(cli, tool string, command string, msg agent.Message) TaskMessageData {
	var telemetry *protocol.ToolTelemetryV1
	if cli != "" {
		outcome := msg.ToolOutcome
		telemetry = &protocol.ToolTelemetryV1{
			CLI: cli, Failed: outcome.Failed, ExitCode: outcome.ExitCode,
			FailureKind: outcome.FailureKind,
			Permissions: toolPermissionSignals(cli, tool, command, msg),
		}
	}
	output, truncated := toolOutputPreview(msg.Output)
	return TaskMessageData{Type: "tool_result", Tool: tool, Output: output, OutputTruncated: &truncated, ToolTelemetry: telemetry}
}

func toolPermissionSignals(provider, tool string, command string, msg agent.Message) []string {
	tool = strings.ToLower(tool)
	failed := msg.ToolOutcome.Failed != nil && *msg.ToolOutcome.Failed
	output := strings.TrimSpace(claudeToolText(provider, msg.Output))
	if output == "" {
		return nil
	}
	approvedDenial := failed && (toolDenial.MatchString(output) ||
		(provider == "claude" && claudeDenial.MatchString(output)) ||
		(provider == "codex" && codexDenial.MatchString(output)))

	switch tool {
	case "bash", "exec_command", "run_command", "terminal", "shell":
		evidence := shellEvidence(command)
		kinds := shellPermissionSignals(provider, evidence, output, failed)
		if approvedDenial {
			kinds = append(kinds, "tool_denied")
		}
		return kinds
	case "edit", "write", "patch_apply", "apply_patch", "edit_file", "write_file":
		if failed && (fileDenial.MatchString(output) || readDenial.MatchString(output)) {
			if approvedDenial {
				return []string{"file_permission", "tool_denied"}
			}
			return []string{"file_permission"}
		}
	case "read", "read_file":
		if failed && readDenial.MatchString(output) {
			return []string{"file_permission"}
		}
	}
	// Native readers and MCP responses can include arbitrary files or posts.
	// A provider denial envelope is evidence here only on an explicit failure.
	if approvedDenial {
		return []string{"tool_denied"}
	}
	return nil
}

func shellPermissionSignals(provider string, evidence shellToolEvidence, output string, failed bool) []string {
	programs := evidence.programs
	var kinds []string
	if (programs["ssh"] || programs["scp"] || programs["sftp"] || programs["git"] || programs["rsync"]) && sshDenial.MatchString(output) {
		kinds = append(kinds, "ssh_key")
	}

	diagnosticOutput := shellOutputAfterExitHeader(provider, output)
	firstLine, _, _ := strings.Cut(diagnosticOutput, "\n")
	var authCodes [2]bool
	addHTTP := func(code string) {
		if code == "401" {
			authCodes[0] = true
		} else if code == "403" {
			authCodes[1] = true
		}
	}
	for _, check := range []struct {
		enabled bool
		output  string
		pattern *regexp.Regexp
	}{
		{programs["curl"], output, curlDenial},
		{programs["wget"], output, wgetDenial},
		{programs["git_remote"], output, gitDenial},
		{programs["git_remote"] && failed, firstLine, gitBareDenial},
		{programs["gh"] && failed, firstLine, ghDenial},
		{programs["curl_headers"], firstLine, httpHeader},
	} {
		if check.enabled {
			for _, match := range check.pattern.FindAllStringSubmatch(check.output, -1) {
				for _, code := range match[1:] {
					addHTTP(code)
				}
			}
		}
	}
	if programs["gh"] && failed {
		if match := ghDenialTail.FindStringSubmatch(ghDiagnosticLine(diagnosticOutput)); match != nil {
			addHTTP(match[1])
		}
	}
	if programs["multica"] && failed {
		switch cli.FormattedAuthorizationStatus(strings.TrimSpace(firstLine)) {
		case 401:
			addHTTP("401")
		case 403:
			addHTTP("403")
		}
	}
	if authCodes[0] {
		kinds = append(kinds, "http_401")
	}
	if authCodes[1] {
		kinds = append(kinds, "http_403")
	}
	if shellFileDenied(evidence, output, failed) {
		kinds = append(kinds, "file_permission")
	}
	return kinds
}

// gh api can write a JSON response without a newline before writing its
// diagnostic to stderr. With merged output, use the end of the JSON value
// to locate the diagnostic on the final line.
func ghDiagnosticLine(output string) string {
	lineStart := strings.LastIndexByte(output, '\n') + 1
	line := output[lineStart:]
	if (strings.HasPrefix(output, "{") || strings.HasPrefix(output, "[")) &&
		(strings.Contains(line, "}gh: ") || strings.Contains(line, "]gh: ")) {
		decoder := json.NewDecoder(strings.NewReader(output))
		var body json.RawMessage
		if err := decoder.Decode(&body); err == nil && decoder.InputOffset() > int64(lineStart) {
			return output[decoder.InputOffset():]
		}
	}
	return line
}

// Strip the provider's envelope only from the beginning of shell output.
// Codex returns command output without adding an exit-code line to it.
func shellOutputAfterExitHeader(provider, output string) string {
	var exitLine *regexp.Regexp
	body := output
	switch provider {
	case "claude":
		exitLine = claudeExitLine
	case "antigravity":
		exitLine = antigravityExitLine
		// The adapter can put a tool error before the command's exit line.
		if strings.HasPrefix(body, "Tool error: ") {
			_, body, _ = strings.Cut(body, "\n")
		}
	default:
		return output
	}
	line, rest, _ := strings.Cut(body, "\n")
	if exitLine.MatchString(strings.TrimSpace(line)) {
		return strings.TrimSpace(rest)
	}
	return output
}

func shellFileDenied(evidence shellToolEvidence, output string, failed bool) bool {
	for _, match := range fileDenial.FindAllStringSubmatch(output, -1) {
		prefix := match[1]
		executable, _, hasDetail := strings.Cut(prefix, ": ")
		program := path.Base(executable)
		switch program {
		case "mkdir", "touch", "chmod", "chown", "cp", "mv", "rm", "tee":
			if hasDetail && evidence.programs[program] {
				return true
			}
		case "cat", "ls":
			// A successful reader can return a file containing an entire
			// diagnostic. Require explicit failure for these commands.
			if hasDetail && failed && evidence.programs[program] {
				return true
			}
		}
		if shellMatch := originShell.FindStringSubmatch(prefix); shellMatch != nil {
			prefix = shellMatch[1]
		}
		if failed && evidence.targets[prefix] {
			return true
		}
	}
	return false
}

// Claude transports the result as JSON (a string or a list of text blocks).
// Other adapters already supply decoded text.
func claudeToolText(cli, output string) string {
	if cli != "claude" || output == "" {
		return output
	}
	var plain string
	if json.Unmarshal([]byte(output), &plain) == nil {
		return plain
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal([]byte(output), &blocks) != nil {
		return ""
	}
	var lines []string
	for _, block := range blocks {
		if block.Type == "text" {
			lines = append(lines, block.Text)
		}
	}
	return strings.Join(lines, "\n")
}
