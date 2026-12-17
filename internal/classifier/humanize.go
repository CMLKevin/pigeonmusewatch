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

// SummaryKind classifies the structured human-readable summary of a command
// so callers (such as a localized TUI) can render it in any language.
type SummaryKind int

const (
	SummaryFallback SummaryKind = iota
	SummaryInteractiveShell
	SummaryEmptyCommand
	SummaryRunningCommand
	SummaryWritingTarget
	SummaryCreatingDir
	SummaryRemovingTarget
	SummaryCopyingTo
	SummaryMovingTo
	SummaryTouchingTarget
	SummaryWritingFile
	SummaryListingTarget
	SummaryListingFiles
	SummarySearchingWith
	SummaryInspectingTarget
	SummaryInspectingFile
	SummaryReadingTarget
	SummaryReadingFiles
	SummaryRunningGitSub
	SummaryRunningGit
	SummaryRunningPythonFile
	SummaryRunningPythonTests
	SummaryRunningPythonCmd
	SummaryPackage3
	SummaryPackage2
	SummaryManagingPackages
	SummaryProcessControl
	SummaryCheckingProcesses
	SummaryHTTPRequest
	SummaryNetworkOp
	SummaryAppleScript
	SummaryScreenCapture
	SummaryOpeningTarget
	SummaryOpeningMacItem
	SummaryGUIAction
	SummaryTmuxSub
	SummaryManagingTmux
	SummaryRunningScript
	SummaryRunningShellScript
)

// Summary is a language-neutral description of a command produced by Describe.
type Summary struct {
	Kind     SummaryKind
	Args     []string
	Fallback string
}

// Describe analyzes a command into a structured, localizable Summary.
func Describe(command string, class string, interactive bool) Summary {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		if interactive {
			return Summary{Kind: SummaryInteractiveShell}
		}
		return Summary{Kind: SummaryEmptyCommand}
	}

	primary := extractPrimaryCommand(trimmed)
	fields := strings.Fields(primary)
	if len(fields) == 0 {
		return Summary{Kind: SummaryRunningCommand}
	}
	verb := firstWord(primary)

	switch class {
	case ClassFileWrite:
		if m := reRedirTarget.FindStringSubmatch(trimmed); len(m) > 1 {
			return Summary{Kind: SummaryWritingTarget, Args: []string{compactTarget(m[1])}}
		}
		if m := reTeeTarget.FindStringSubmatch(trimmed); len(m) > 1 {
			return Summary{Kind: SummaryWritingTarget, Args: []string{compactTarget(m[1])}}
		}
		if len(fields) >= 2 {
			target := compactTarget(fields[len(fields)-1])
			switch verb {
			case "mkdir":
				return Summary{Kind: SummaryCreatingDir, Args: []string{target}}
			case "rm":
				return Summary{Kind: SummaryRemovingTarget, Args: []string{target}}
			case "cp":
				return Summary{Kind: SummaryCopyingTo, Args: []string{target}}
			case "mv":
				return Summary{Kind: SummaryMovingTo, Args: []string{target}}
			case "touch":
				return Summary{Kind: SummaryTouchingTarget, Args: []string{target}}
			}
		}
		return Summary{Kind: SummaryWritingFile}

	case ClassFileRead:
		target := lastArg(fields)
		switch verb {
		case "ls", "ll", "find", "fd", "tree":
			if target != "" {
				return Summary{Kind: SummaryListingTarget, Args: []string{compactTarget(target)}}
			}
			return Summary{Kind: SummaryListingFiles}
		case "grep", "rg", "egrep", "fgrep":
			return Summary{Kind: SummarySearchingWith, Args: []string{verb}}
		case "tail", "head":
			if target != "" {
				return Summary{Kind: SummaryInspectingTarget, Args: []string{compactTarget(target)}}
			}
			return Summary{Kind: SummaryInspectingFile}
		default:
			if target != "" {
				return Summary{Kind: SummaryReadingTarget, Args: []string{compactTarget(target)}}
			}
			return Summary{Kind: SummaryReadingFiles}
		}

	case ClassGit:
		if len(fields) >= 2 {
			return Summary{Kind: SummaryRunningGitSub, Args: []string{verb, fields[1]}}
		}
		return Summary{Kind: SummaryRunningGit}

	case ClassPython:
		for _, f := range fields[1:] {
			if strings.HasSuffix(f, ".py") {
				return Summary{Kind: SummaryRunningPythonFile, Args: []string{compactTarget(f)}}
			}
		}
		if verb == "pytest" {
			return Summary{Kind: SummaryRunningPythonTests}
		}
		return Summary{Kind: SummaryRunningPythonCmd}

	case ClassPackage:
		if len(fields) >= 3 {
			return Summary{Kind: SummaryPackage3, Args: []string{verb, fields[1], fields[2]}}
		}
		if len(fields) >= 2 {
			return Summary{Kind: SummaryPackage2, Args: []string{verb, fields[1]}}
		}
		return Summary{Kind: SummaryManagingPackages}

	case ClassProcessControl:
		if len(fields) >= 2 {
			return Summary{Kind: SummaryProcessControl, Args: []string{verb, compactTarget(fields[1])}}
		}
		return Summary{Kind: SummaryCheckingProcesses}

	case ClassNetwork:
		if verb == "curl" || verb == "wget" {
			return Summary{Kind: SummaryHTTPRequest, Args: []string{verb}}
		}
		return Summary{Kind: SummaryNetworkOp, Args: []string{verb}}

	case ClassGUI:
		switch verb {
		case "osascript":
			return Summary{Kind: SummaryAppleScript}
		case "screencapture":
			return Summary{Kind: SummaryScreenCapture}
		case "open":
			if len(fields) >= 2 {
				return Summary{Kind: SummaryOpeningTarget, Args: []string{compactTarget(fields[1])}}
			}
			return Summary{Kind: SummaryOpeningMacItem}
		default:
			return Summary{Kind: SummaryGUIAction, Args: []string{verb}}
		}

	case ClassTmux:
		if len(fields) >= 2 {
			return Summary{Kind: SummaryTmuxSub, Args: []string{fields[1]}}
		}
		return Summary{Kind: SummaryManagingTmux}

	case ClassShellScript:
		if len(fields) >= 2 && (verb == "bash" || verb == "zsh" || verb == "sh") && !strings.HasPrefix(fields[1], "-") {
			return Summary{Kind: SummaryRunningScript, Args: []string{compactTarget(fields[1])}}
		}
		return Summary{Kind: SummaryRunningShellScript}
	}

	// Fallback: clean first line truncated gently on rune boundaries.
	firstLine := strings.SplitN(trimmed, "\n", 2)[0]
	runes := []rune(firstLine)
	if len(runes) > 56 {
		return Summary{Kind: SummaryFallback, Fallback: string(runes[:53]) + "..."}
	}
	return Summary{Kind: SummaryFallback, Fallback: firstLine}
}

// Humanize produces a calm, plain-language English summary of a command for
// Muse-style agent cards and timeline titles when no explicit label is provided.
func Humanize(command string, class string, interactive bool) string {
	s := Describe(command, class, interactive)
	switch s.Kind {
	case SummaryInteractiveShell:
		return "Interactive login shell"
	case SummaryEmptyCommand:
		return "Empty command"
	case SummaryRunningCommand:
		return "Running command"
	case SummaryWritingTarget:
		return "Writing " + s.Args[0]
	case SummaryCreatingDir:
		return "Creating directory " + s.Args[0]
	case SummaryRemovingTarget:
		return "Removing " + s.Args[0]
	case SummaryCopyingTo:
		return "Copying to " + s.Args[0]
	case SummaryMovingTo:
		return "Moving to " + s.Args[0]
	case SummaryTouchingTarget:
		return "Touching " + s.Args[0]
	case SummaryWritingFile:
		return "Writing file"
	case SummaryListingTarget:
		return "Listing " + s.Args[0]
	case SummaryListingFiles:
		return "Listing files"
	case SummarySearchingWith:
		return "Searching files with " + s.Args[0]
	case SummaryInspectingTarget:
		return fmt.Sprintf("Inspecting %s", s.Args[0])
	case SummaryInspectingFile:
		return "Inspecting file"
	case SummaryReadingTarget:
		return "Reading " + s.Args[0]
	case SummaryReadingFiles:
		return "Reading files"
	case SummaryRunningGitSub:
		return fmt.Sprintf("Running %s %s", s.Args[0], s.Args[1])
	case SummaryRunningGit:
		return "Running git"
	case SummaryRunningPythonFile:
		return "Running Python " + s.Args[0]
	case SummaryRunningPythonTests:
		return "Running Python tests"
	case SummaryRunningPythonCmd:
		return "Running Python command"
	case SummaryPackage3:
		return fmt.Sprintf("Package %s %s %s", s.Args[0], s.Args[1], s.Args[2])
	case SummaryPackage2:
		return fmt.Sprintf("Package %s %s", s.Args[0], s.Args[1])
	case SummaryManagingPackages:
		return "Managing packages"
	case SummaryProcessControl:
		return fmt.Sprintf("Process control: %s %s", s.Args[0], s.Args[1])
	case SummaryCheckingProcesses:
		return "Checking processes"
	case SummaryHTTPRequest:
		return "HTTP request via " + s.Args[0]
	case SummaryNetworkOp:
		return "Network operation (" + s.Args[0] + ")"
	case SummaryAppleScript:
		return "Automating macOS UI via AppleScript"
	case SummaryScreenCapture:
		return "Capturing screen"
	case SummaryOpeningTarget:
		return "Opening " + s.Args[0]
	case SummaryOpeningMacItem:
		return "Opening macOS item"
	case SummaryGUIAction:
		return "GUI action (" + s.Args[0] + ")"
	case SummaryTmuxSub:
		return "tmux " + s.Args[0]
	case SummaryManagingTmux:
		return "Managing tmux"
	case SummaryRunningScript:
		return "Running script " + s.Args[0]
	case SummaryRunningShellScript:
		return "Running shell script"
	default:
		return s.Fallback
	}
}

func compactTarget(raw string) string {
	s := strings.Trim(raw, `"'`)
	if s == "" {
		return ""
	}
	if len([]rune(s)) <= 34 {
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
