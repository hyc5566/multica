package daemon

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/mattn/go-shellwords"
	"github.com/multica-ai/multica/server/pkg/agent"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

var (
	sshDenial  = regexp.MustCompile(`(?im)^(?:[^\s:]+@[^\s:]+: |ssh: )?permission denied \([^)\r\n]*\bpublickey\b[^)\r\n]*\)\.?[ \t\r]*$`)
	fileDenial = regexp.MustCompile(`(?im)^(?:[^\r\n:]+: ){1,5}(?:permission denied|operation not permitted|access is denied|read-only file system)\.?[ \t\r]*$`)
	curlDenial = regexp.MustCompile(`(?im)^curl: \(22\) the requested url returned error: (401|403)\b`)
	wgetDenial = regexp.MustCompile(`(?im)^(?:wget: )?error (401|403): (?:unauthorized|forbidden)\b`)
	httpCLI    = regexp.MustCompile(`(?im)^(?:gh|multica): (?:[^\r\n]*?\b)?(?:http(?: error)?[ :]+|status(?: code)?[ :]+)(401|403)\b`)
	httpHeader = regexp.MustCompile(`(?i)^http/[0-9.]+[ \t]+(401|403)\b`)
	readDenial = regexp.MustCompile(`(?i)^(?:error: |tool error: )?(?:EACCES|EPERM): (?:permission denied|operation not permitted)\b`)
	toolDenial = regexp.MustCompile(`(?i)^(?:error: |tool error: )?(?:exec command rejected by user|command denied by sandbox|tool use was denied|tool use rejected by user|the user (?:doesn't want to proceed with|rejected) this tool use|permission to use [a-z0-9_.:-]+ (?:was|has been) denied)\b`)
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

func toolPermissionSignals(cli, tool string, command string, msg agent.Message) []string {
	tool = strings.ToLower(tool)
	failed := msg.ToolOutcome.Failed != nil && *msg.ToolOutcome.Failed
	var programs map[string]bool
	var fileTool bool
	switch tool {
	case "bash", "exec_command", "run_command", "terminal", "shell":
		programs = make(map[string]bool)
		shellPrograms(command, programs, 0)
	case "edit", "write", "patch_apply", "apply_patch", "edit_file", "write_file":
		fileTool = true
		if !failed {
			return nil
		}
	default:
		// Read tools and MCP responses may contain arbitrary files or posts.
		// Only accept a provider denial envelope on an explicitly failed call.
		if !failed {
			return nil
		}
		output := strings.TrimSpace(claudeToolText(cli, msg.Output))
		if toolDenial.MatchString(output) {
			return []string{"tool_denied"}
		}
		if (tool == "read" || tool == "read_file") && readDenial.MatchString(output) {
			return []string{"file_permission"}
		}
		return nil
	}

	output := strings.TrimSpace(claudeToolText(cli, msg.Output))
	var kinds []string
	if (programs["ssh"] || programs["scp"] || programs["sftp"] || programs["git"] || programs["rsync"]) && sshDenial.MatchString(output) {
		kinds = append(kinds, "ssh_key")
	}
	for _, check := range []struct {
		enabled bool
		pattern *regexp.Regexp
	}{
		{programs["curl"], curlDenial},
		{programs["wget"], wgetDenial},
		{programs["gh"] || programs["multica"], httpCLI},
		{programs["curl_headers"], httpHeader},
	} {
		if !check.enabled {
			continue
		}
		for _, match := range check.pattern.FindAllStringSubmatch(output, -1) {
			kind := "http_" + match[1]
			if !programs[kind] {
				kinds = append(kinds, kind)
				programs[kind] = true
			}
		}
	}
	if fileTool ||
		programs["mkdir"] || programs["touch"] || programs["chmod"] || programs["chown"] ||
		programs["cp"] || programs["mv"] || programs["rm"] || programs["tee"] ||
		programs["sh"] || programs["bash"] || programs["zsh"] {
		if fileDenial.MatchString(output) {
			kinds = append(kinds, "file_permission")
		}
	}
	if failed && toolDenial.MatchString(output) {
		kinds = append(kinds, "tool_denied")
	}
	return kinds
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

// Parse argv without expansion or command substitution. Only the executable of
// each simple command is evidence that a matching diagnostic came from it.
func shellPrograms(command string, programs map[string]bool, depth int) {
	if depth > 2 {
		return
	}
	parser := shellwords.NewParser()
	parser.ParseEnv = false
	parser.ParseBacktick = false
	parser.SetExcludeSeparators('<', '>')
	for command != "" {
		args, err := parser.Parse(command)
		if err != nil {
			return
		}
		for len(args) > 0 && strings.Contains(args[0], "=") {
			args = args[1:]
		}
		if len(args) > 0 {
			program := path.Base(args[0])
			if (program == "sh" || program == "bash" || program == "zsh") && len(args) >= 3 &&
				(args[1] == "-c" || args[1] == "-lc" || args[1] == "-cl") {
				shellPrograms(args[2], programs, depth+1)
			} else {
				programs[program] = true
				if program == "curl" {
					for _, arg := range args[1:] {
						if slices.Contains([]string{"-I", "-i", "-sI", "-sSI", "-si", "-sSi", "--head", "--include"}, arg) {
							programs["curl_headers"] = true
						}
					}
				}
			}
		}
		if parser.Position < 0 {
			return
		}
		// shellwords reports a rune offset where it encountered an operator.
		runes := []rune(command)
		command = strings.TrimLeft(string(runes[parser.Position:]), ";&| \t\r\n")
	}
}
