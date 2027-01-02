package daemon

import (
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type shellToolEvidence struct {
	programs map[string]bool
	targets  map[string]bool
}

func shellEvidence(command string) shellToolEvidence {
	evidence := shellToolEvidence{
		programs: make(map[string]bool),
		targets:  make(map[string]bool),
	}
	evidence.parse(command, 0)
	return evidence
}

// Inspect Bash syntax only. This sees commands inside compound statements and
// substitutions without evaluating variables, consulting the environment or
// running any part of the command.
func (e shellToolEvidence) parse(command string, depth int) {
	if len(command) == 0 || len(command) > 64<<10 || depth > 3 {
		return
	}
	tree, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		return
	}
	syntax.Walk(tree, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.FuncDecl:
			// A definition alone does not invoke anything in the body.
			return false
		case *syntax.CallExpr:
			if len(node.Args) == 0 {
				break
			}
			args := make([]string, 0, len(node.Args))
			for _, word := range node.Args {
				args = append(args, telemetryShellWord(word.Parts))
			}
			e.collect(args, depth)
		case *syntax.Redirect:
			switch node.Op {
			case syntax.RdrIn, syntax.RdrOut, syntax.AppOut, syntax.RdrInOut,
				syntax.ClbOut, syntax.RdrAll, syntax.AppAll:
				if target := telemetryShellWord(node.Word.Parts); target != "" {
					e.targets[target] = true
				}
			}
		}
		return true
	})
}

func telemetryShellWord(parts []syntax.WordPart) string {
	var value strings.Builder
	for _, part := range parts {
		switch part := part.(type) {
		case *syntax.Lit:
			value.WriteString(part.Value)
		case *syntax.SglQuoted:
			if part.Dollar {
				return ""
			}
			value.WriteString(part.Value)
		case *syntax.DblQuoted:
			if part.Dollar {
				return ""
			}
			quoted := telemetryShellWord(part.Parts)
			if quoted == "" && len(part.Parts) != 0 {
				return ""
			}
			value.WriteString(quoted)
		case *syntax.ParamExp:
			// Recognize the daemon-provided CLI alias by its syntax. Its value
			// and all other parameters remain unevaluated.
			if len(parts) != 1 || part.Param.Value != "MULTICA_CLI_PATH" ||
				part.Excl || part.Length || part.Width || part.Index != nil ||
				part.Slice != nil || part.Repl != nil || part.Names != 0 || part.Exp != nil {
				return ""
			}
			return "multica"
		default:
			return ""
		}
	}
	return value.String()
}

func (e shellToolEvidence) collect(args []string, depth int) {
	for len(args) > 0 && args[0] != "" {
		program := path.Base(args[0])
		switch program {
		case "env", "sudo", "timeout", "command", "exec":
			args = wrappedToolArgs(program, args[1:])
			continue
		case "sh", "bash", "zsh", "dash", "ksh":
			for i, arg := range args[1:] {
				if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c") {
					if i+2 < len(args) {
						e.parse(args[i+2], depth+1)
					}
					return
				}
				if arg != "" && !strings.HasPrefix(arg, "-") {
					e.targets[arg] = true
					break
				}
			}
		}

		e.programs[program] = true
		e.targets[args[0]] = true
		switch program {
		case "curl":
			for _, arg := range args[1:] {
				if slices.Contains([]string{"-I", "-i", "-sI", "-sSI", "-si", "-sSi", "--head", "--include"}, arg) {
					e.programs["curl_headers"] = true
				}
			}
		case "git":
			e.programs["git_remote"] = e.programs["git_remote"] || gitRemoteCommand(args[1:])
		}
		return
	}
}

func gitRemoteCommand(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if slices.Contains([]string{"-c", "-C", "--config-env", "--exec-path", "--git-dir", "--work-tree", "--namespace"}, arg) {
			i++
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			return slices.Contains([]string{"push", "pull", "fetch", "clone", "ls-remote", "submodule"}, arg)
		}
	}
	return false
}

// Skip the wrapper's options and operands before inspecting its command.
func wrappedToolArgs(wrapper string, args []string) []string {
	var valueOptions []string
	switch wrapper {
	case "env":
		valueOptions = []string{"-u", "--unset", "-C", "--chdir", "-a", "--argv0"}
	case "sudo":
		valueOptions = []string{"-u", "--user", "-g", "--group", "-h", "--host", "-C", "--close-from", "-D", "--chdir", "-R", "--chroot", "-T", "--command-timeout", "-p", "--prompt", "-r", "--role", "-t", "--type"}
	case "timeout":
		valueOptions = []string{"-s", "--signal", "-k", "--kill-after"}
	case "exec":
		valueOptions = []string{"-a"}
	}

	for len(args) > 0 {
		arg := args[0]
		switch {
		case arg == "--":
			args = args[1:]
		case slices.Contains(valueOptions, arg):
			if len(args) < 2 {
				return nil
			}
			args = args[2:]
			continue
		case strings.HasPrefix(arg, "-") && arg != "-":
			// These forms report information or build a command dynamically.
			flag, _, _ := strings.Cut(arg, "=")
			if flag == "--version" || flag == "--help" ||
				(wrapper == "command" && (flag == "-v" || flag == "-V")) ||
				(wrapper == "env" && (flag == "-S" || flag == "--split-string")) ||
				(wrapper == "sudo" && slices.Contains([]string{"-v", "-V", "-l", "--list", "-e", "--edit", "-i", "--login", "-s", "--shell"}, flag)) {
				return nil
			}
			args = args[1:]
			continue
		case (wrapper == "env" || wrapper == "sudo") && strings.Contains(arg, "=") && !strings.Contains(strings.SplitN(arg, "=", 2)[0], "/"):
			args = args[1:]
			continue
		}
		break
	}
	if wrapper == "timeout" && len(args) > 0 {
		args = args[1:] // duration
	}
	return args
}
