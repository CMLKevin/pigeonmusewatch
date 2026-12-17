package classifier

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reRedirTarget = regexp.MustCompile(`>{1,2}\s*([^\s;&|]+)`)
	reTeeTarget   = regexp.MustCompile(`\btee\s+(?:-[a-zA-Z]+\s+)*([^\s;&|]+)`)
)

// Humanize produces a calm, plain-language summary of a command for Muse-style
// agent cards and timeline titles when no explicit label is provided.
func Humanize(command string, class string, interactive bool) string {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		if interactive {
			return "Interactive login shell"
		}
		return "Empty command"
	}

	primary := extractPrimaryCommand(trimmed)
	fields := strings.Fields(primary)
	if len(fields) == 0 {
		return "Running command"
	}
	verb := firstWord(primary)

	switch class {
	case ClassFileWrite:
		if m := reRedirTarget.FindStringSubmatch(trimmed); len(m) > 1 {
			return "Writing " + compactTarget(m[1])
		}
		if m := reTeeTarget.FindStringSubmatch(trimmed); len(m) > 1 {
			return "Writing " + compactTarget(m[1])
		}
		if len(fields) >= 2 {
			switch verb {
			case "mkdir":
				return "Creating directory " + compactTarget(fields[len(fields)-1])
			case "rm":
				return "Removing " + compactTarget(fields[len(fields)-1])
			case "cp":
				return "Copying to " + compactTarget(fields[len(fields)-1])
			case "mv":
				return "Moving to " + compactTarget(fields[len(fields)-1])
			case "touch":
				return "Touching " + compactTarget(fields[len(fields)-1])
			}
		}
		return "Writing file"

	case ClassFileRead:
		target := lastArg(fields)
		switch verb {
		case "ls", "ll", "find", "fd", "tree":
			if target != "" {
				return "Listing " + compactTarget(target)
			}
			return "Listing files"
		case "grep", "rg", "egrep", "fgrep":
			return "Searching files with " + verb
		case "tail", "head":
			if target != "" {
				return fmt.Sprintf("Inspecting %s", compactTarget(target))
			}
			return "Inspecting file"
		default:
			if target != "" {
				return "Reading " + compactTarget(target)
			}
			return "Reading files"
		}

	case ClassGit:
		if len(fields) >= 2 {
			return fmt.Sprintf("Running %s %s", verb, fields[1])
		}
		return "Running git"

	case ClassPython:
		for _, f := range fields[1:] {
			if strings.HasSuffix(f, ".py") {
				return "Running Python " + compactTarget(f)
			}
		}
		if verb == "pytest" {
			return "Running Python tests"
		}
		return "Running Python command"

	case ClassPackage:
		if len(fields) >= 3 {
			return fmt.Sprintf("Package %s %s %s", verb, fields[1], fields[2])
		}
		if len(fields) >= 2 {
			return fmt.Sprintf("Package %s %s", verb, fields[1])
		}
		return "Managing packages"

	case ClassProcessControl:
		if len(fields) >= 2 {
			return fmt.Sprintf("Process control: %s %s", verb, compactTarget(fields[1]))
		}
		return "Checking processes"

	case ClassNetwork:
		if verb == "curl" || verb == "wget" {
			return "HTTP request via " + verb
		}
		return "Network operation (" + verb + ")"

	case ClassGUI:
		switch verb {
		case "osascript":
			return "Automating macOS UI via AppleScript"
		case "screencapture":
			return "Capturing screen"
		case "open":
			if len(fields) >= 2 {
				return "Opening " + compactTarget(fields[1])
			}
			return "Opening macOS item"
		default:
			return "GUI action (" + verb + ")"
		}

	case ClassTmux:
		if len(fields) >= 2 {
			return "tmux " + fields[1]
		}
		return "Managing tmux"

	case ClassShellScript:
		if len(fields) >= 2 && (verb == "bash" || verb == "zsh" || verb == "sh") && !strings.HasPrefix(fields[1], "-") {
			return "Running script " + compactTarget(fields[1])
		}
		return "Running shell script"
	}

	// Fallback: clean first line truncated gently.
	firstLine := strings.SplitN(trimmed, "\n", 2)[0]
	if len(firstLine) > 56 {
		return firstLine[:53] + "..."
	}
	return firstLine
}

func compactTarget(raw string) string {
	s := strings.Trim(raw, `"'`)
	if s == "" {
		return ""
	}
	if len(s) <= 34 {
		return s
	}
	base := filepath.Base(s)
	dir := filepath.Base(filepath.Dir(s))
	if dir != "." && dir != "/" {
		return dir + "/" + base
	}
	return base
}

func lastArg(fields []string) string {
	for i := len(fields) - 1; i >= 1; i-- {
		f := fields[i]
		if !strings.HasPrefix(f, "-") && f != "|" && f != "&&" && f != ";" {
			return f
		}
	}
	return ""
}
