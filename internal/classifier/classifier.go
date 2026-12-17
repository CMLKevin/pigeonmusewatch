package classifier

import (
	"regexp"
	"strings"
)

// Supported command class identifiers.
const (
	ClassFileWrite      = "file-write"
	ClassFileRead       = "file-read"
	ClassPython         = "python"
	ClassShellScript    = "shell-script"
	ClassGit            = "git"
	ClassNetwork        = "network"
	ClassProcessControl = "process-control"
	ClassPackage        = "package"
	ClassGUI            = "gui"
	ClassTmux           = "tmux"
	ClassOther          = "other"
)

// AllClasses lists all built-in classes in display/filter order.
var AllClasses = []string{
	ClassFileWrite,
	ClassFileRead,
	ClassPython,
	ClassShellScript,
	ClassGit,
	ClassNetwork,
	ClassProcessControl,
	ClassPackage,
	ClassGUI,
	ClassTmux,
	ClassOther,
}

// Rule maps a predicate over the full command and its normalized primary command
// to a class name. Rules are evaluated in order; the first matching rule wins.
type Rule struct {
	Class string
	Match func(fullCmd, primaryCmd string) bool
}

// Classifier holds an ordered list of classification rules.
type Classifier struct {
	Rules []Rule
}

var (
	reEnvAssign    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	reHeredocWrite = regexp.MustCompile(`(^|[;&|(\s])(cat|tee|dd)\b[^#\n]*(>{1,2}|<<)`)
	reCatRedirect  = regexp.MustCompile(`(^|[;&|(\s])cat\s*>{1,2}`)
	reTee          = regexp.MustCompile(`(^|[;&|(\s])tee(\s|$)`)
	reRedirWrite   = regexp.MustCompile(`(^|[^0-9&>])>{1,2}\s*[^&\s]`)
	reDevNullRedir = regexp.MustCompile(`>{1,2}\s*/dev/null(\b|$)`)
	reSedInPlace   = regexp.MustCompile(`(^|[;&|(\s])sed\s+[^\n]*-i\b`)
	reChainedCd    = regexp.MustCompile(`^\s*(cd\s+[^;&\n]+|pushd\s+[^;&\n]+|export\s+[^;&\n]+|set\s+-[a-zA-Z]+)\s*(?:&&|;)\s*`)
	reShellScript  = regexp.MustCompile(`(^|\s)(\.?/[^\s]+\.(sh|zsh|bash)|/bin/(ba|z)?sh)\b`)
)

// Default returns a Classifier configured with the built-in rule set.
func Default() *Classifier {
	return &Classifier{
		Rules: defaultRules(),
	}
}

// AddRule prepends a custom rule so callers can extend classification without
// modifying core code.
func (c *Classifier) AddRule(r Rule) {
	c.Rules = append([]Rule{r}, c.Rules...)
}

// Classify returns the class badge name for a command string.
func (c *Classifier) Classify(command string, interactive bool) string {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		if interactive {
			return ClassShellScript
		}
		return ClassOther
	}
	primary := extractPrimaryCommand(trimmed)
	for _, r := range c.Rules {
		if r.Match != nil && r.Match(trimmed, primary) {
			return r.Class
		}
	}
	return ClassOther
}

// ClassifyDefault is a convenience helper using the default rule set.
func ClassifyDefault(command string, interactive bool) string {
	return defaultClassifier.Classify(command, interactive)
}

var defaultClassifier = Default()

// extractPrimaryCommand strips leading directory changes (cd ... &&), exports,
// set -e, env prefixes, and inline VAR=val assignments to surface the main verb.
func extractPrimaryCommand(cmd string) string {
	s := strings.TrimSpace(cmd)
	for i := 0; i < 6; i++ {
		loc := reChainedCd.FindStringIndex(s)
		if loc == nil {
			break
		}
		s = strings.TrimSpace(s[loc[1]:])
	}
	// Strip leading inline env assignments (FOO=bar BAZ=1 cmd ...)
	fields := strings.Fields(s)
	idx := 0
	for idx < len(fields) {
		f := fields[idx]
		if f == "env" || f == "command" || f == "time" || f == "nice" {
			idx++
			continue
		}
		if reEnvAssign.MatchString(f) {
			idx++
			continue
		}
		break
	}
	if idx < len(fields) {
		return strings.Join(fields[idx:], " ")
	}
	return s
}

func firstWord(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	w := fields[0]
	// Strip path prefix (e.g. /opt/homebrew/bin/python3 -> python3)
	if slash := strings.LastIndex(w, "/"); slash >= 0 && slash+1 < len(w) {
		return w[slash+1:]
	}
	return w
}

func hasAnyPrefixWord(primary string, words ...string) bool {
	w := firstWord(primary)
	for _, cand := range words {
		if w == cand {
			return true
		}
	}
	return false
}

func hasNonNullFileRedirect(cmd string) bool {
	cleaned := reDevNullRedir.ReplaceAllString(cmd, "")
	return reRedirWrite.MatchString(cleaned)
}

func defaultRules() []Rule {
	return []Rule{
		// 1. Explicit file-write idioms first (e.g. cat > file.py << EOF must be file-write, not python/file-read).
		{
			Class: ClassFileWrite,
			Match: func(full, primary string) bool {
				if reCatRedirect.MatchString(full) || reHeredocWrite.MatchString(full) || reTee.MatchString(full) || reSedInPlace.MatchString(full) {
					return true
				}
				w := firstWord(primary)
				if w == "cat" && hasNonNullFileRedirect(primary) {
					return true
				}
				if (w == "echo" || w == "printf") && hasNonNullFileRedirect(primary) {
					return true
				}
				if w == "dd" && strings.Contains(primary, "of=") {
					return true
				}
				if w == "cp" || w == "mv" || w == "install" || w == "touch" || w == "mkdir" || w == "rm" || w == "truncate" {
					return true
				}
				return false
			},
		},
		// 2. tmux commands.
		{
			Class: ClassTmux,
			Match: func(full, primary string) bool {
				return hasAnyPrefixWord(primary, "tmux")
			},
		},
		// 3. GUI / macOS desktop automation.
		{
			Class: ClassGUI,
			Match: func(full, primary string) bool {
				return hasAnyPrefixWord(primary, "osascript", "open", "cliclick", "screencapture", "pbcopy", "pbpaste", "defaults", "say", "xdotool", "xclip", "wl-copy")
			},
		},
		// 4. Process control & service management.
		{
			Class: ClassProcessControl,
			Match: func(full, primary string) bool {
				return hasAnyPrefixWord(primary, "pgrep", "pkill", "kill", "killall", "nohup", "launchctl", "ps", "top", "htop", "screen", "caffeinate", "jobs", "disown")
			},
		},
		// 5. Package managers.
		{
			Class: ClassPackage,
			Match: func(full, primary string) bool {
				w := firstWord(primary)
				if w == "brew" || w == "pip" || w == "pip3" || w == "npm" || w == "npx" || w == "pnpm" || w == "yarn" || w == "cargo" || w == "gem" {
					return true
				}
				if w == "uv" && (strings.Contains(primary, "uv pip") || strings.Contains(primary, "uv add") || strings.Contains(primary, "uv tool") || strings.Contains(primary, "uv sync")) {
					return true
				}
				if (w == "python" || w == "python3") && strings.Contains(primary, "-m pip") {
					return true
				}
				return false
			},
		},
		// 6. Git / GitHub CLI.
		{
			Class: ClassGit,
			Match: func(full, primary string) bool {
				return hasAnyPrefixWord(primary, "git", "gh")
			},
		},
		// 7. Network / remote transfer tools.
		{
			Class: ClassNetwork,
			Match: func(full, primary string) bool {
				if hasAnyPrefixWord(primary, "curl", "wget", "ssh", "scp", "sftp", "rsync", "nc", "ncat", "dig", "nslookup", "ping", "traceroute", "ifconfig", "networksetup", "tailscale", "netstat") {
					return true
				}
				if firstWord(primary) == "lsof" && strings.Contains(primary, "-i") {
					return true
				}
				return false
			},
		},
		// 8. Python execution.
		{
			Class: ClassPython,
			Match: func(full, primary string) bool {
				if hasAnyPrefixWord(primary, "python", "python3", "pytest", "ipython", "ruff", "mypy") {
					return true
				}
				if firstWord(primary) == "uv" && strings.Contains(primary, "uv run") {
					return true
				}
				return false
			},
		},
		// 9. File reads / filesystem inspection.
		{
			Class: ClassFileRead,
			Match: func(full, primary string) bool {
				return hasAnyPrefixWord(primary, "cat", "head", "tail", "less", "more", "ls", "ll", "find", "fd", "rg", "grep", "egrep", "fgrep", "awk", "sed", "wc", "stat", "file", "du", "df", "tree", "readlink", "realpath", "md5", "shasum", "sha256sum", "diff", "jq")
			},
		},
		// 10. Shell scripts / explicit shell invocations / multi-line scripts.
		{
			Class: ClassShellScript,
			Match: func(full, primary string) bool {
				if hasAnyPrefixWord(primary, "bash", "zsh", "sh", "source", ".") {
					return true
				}
				if reShellScript.MatchString(primary) {
					return true
				}
				if strings.Contains(full, "\n") {
					return true
				}
				return false
			},
		},
	}
}
