package ctxtag

import (
	"regexp"
	"strings"
)

const (
	// PrimaryEnvVar is the canonical documented context-tag environment variable.
	PrimaryEnvVar = "AGENT_CTX"
	UntaggedAgent = "untagged"
	DefaultStream = "general"
)

// ParsedContext holds extracted context-tag identity metadata and the
// command text with any leading *_CTX prefix stripped for display and classification.
type ParsedContext struct {
	Agent           string
	Session         string
	Label           string
	Stream          string
	Tagged          bool
	StrippedCommand string
}

// StreamRule maps a pattern on a command to a fallback workstream name
// for untagged traffic. Order matters: first match wins.
type StreamRule struct {
	Name  string
	Match func(cmd string) bool
}

var (
	// reCtxPrefix matches AGENT_CTX= and any compatible uppercase <NAME>_CTX= prefix.
	// Requiring a valid agent=<name> payload keeps unrelated *_CTX variables fail-open.
	reCtxPrefix    = regexp.MustCompile(`^[A-Z][A-Z0-9_]*_CTX=`)
	reGitStream    = regexp.MustCompile(`(^|[\s;&|(/])(git|gh)(\s|$)`)
	reDockerStream = regexp.MustCompile(`(^|[\s;&|(/])(docker|docker-compose)(\s|$)`)
	reTmuxStream   = regexp.MustCompile(`(^|[\s;&|(/])tmux(\s|$)`)
)

// DefaultStreamRules defines the small, extensible mapping table for untagged commands.
// Add new entries here to route additional projects or tools to dedicated streams.
var DefaultStreamRules = []StreamRule{
	{
		Name: "pigeonmusewatch",
		Match: func(cmd string) bool {
			return strings.Contains(strings.ToLower(cmd), "pigeonmusewatch")
		},
	},
	{
		Name: "tmux",
		Match: func(cmd string) bool {
			return reTmuxStream.MatchString(cmd)
		},
	},
	{
		Name: "git",
		Match: func(cmd string) bool {
			return reGitStream.MatchString(cmd)
		},
	},
	{
		Name: "docker",
		Match: func(cmd string) bool {
			return reDockerStream.MatchString(cmd)
		},
	},
}

// DeriveStream classifies an untagged command into a fallback workstream.
func DeriveStream(command string) string {
	for _, r := range DefaultStreamRules {
		if r.Match != nil && r.Match(command) {
			return r.Name
		}
	}
	return DefaultStream
}

// Parse extracts a leading AGENT_CTX (or compatible uppercase *_CTX) tag from a
// remote SSH command.
//
// Supported forms (leading whitespace allowed):
//  1. Inline env assignment:
//     AGENT_CTX=<value> <command>
//  2. Export statement:
//     export AGENT_CTX=<value>; <command>
//     (also accepts && or newline separator after the export statement)
//
// Value format:
//   Semicolon-separated k=v pairs, optionally wrapped in double or single quotes:
//   agent=<name>;session=<id>;label=<short human label>
//
// Fail-open: any missing, empty, or malformed tag returns Agent="untagged"
// with Tagged=false and StrippedCommand=command, never failing or altering execution.
func Parse(command string) ParsedContext {
	untagged := func() ParsedContext {
		return ParsedContext{
			Agent:           UntaggedAgent,
			Stream:          DeriveStream(command),
			Tagged:          false,
			StrippedCommand: command,
		}
	}

	s := strings.TrimLeft(command, " \t")
	isExport := false
	if strings.HasPrefix(s, "export") && len(s) > len("export") && isSpace(s[len("export")]) {
		isExport = true
		s = strings.TrimLeft(s[len("export"):], " \t")
	}

	loc := reCtxPrefix.FindStringIndex(s)
	if loc == nil {
		return untagged()
	}
	rest := s[loc[1]:]
	if len(rest) == 0 {
		return untagged()
	}

	val, afterVal, ok := parseShellValue(rest, isExport)
	if !ok {
		return untagged()
	}

	// Verify separator between assignment and actual command.
	stripped, sepOK := consumeSeparator(afterVal, isExport)
	if !sepOK {
		return untagged()
	}

	agent, session, label, kvOK := parseKVPayload(val)
	if !kvOK {
		return untagged()
	}

	return ParsedContext{
		Agent:           agent,
		Session:         session,
		Label:           label,
		Stream:          "",
		Tagged:          true,
		StrippedCommand: stripped,
	}
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t'
}

// parseShellValue reads a double-quoted, single-quoted, or unquoted shell value.
func parseShellValue(s string, isExport bool) (val string, rest string, ok bool) {
	switch s[0] {
	case '"':
		var b strings.Builder
		escaped := false
		for i := 1; i < len(s); i++ {
			ch := s[i]
			if escaped {
				b.WriteByte(ch)
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				return b.String(), s[i+1:], true
			}
			b.WriteByte(ch)
		}
		// Unterminated double quote.
		return "", "", false

	case '\'':
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			// Unterminated single quote.
			return "", "", false
		}
		return s[1 : 1+end], s[1+end+1:], true

	default:
		// Unquoted value runs until whitespace or (for export form) ';' / '&' / '\n'.
		i := 0
		for i < len(s) {
			ch := s[i]
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
				break
			}
			if isExport && (ch == ';' || ch == '&') {
				break
			}
			i++
		}
		if i == 0 {
			return "", "", false
		}
		return s[:i], s[i:], true
	}
}

func consumeSeparator(afterVal string, isExport bool) (string, bool) {
	if isExport {
		t := strings.TrimLeft(afterVal, " \t")
		switch {
		case strings.HasPrefix(t, ";"):
			return strings.TrimLeft(t[1:], " \t\r\n"), true
		case strings.HasPrefix(t, "&&"):
			return strings.TrimLeft(t[2:], " \t\r\n"), true
		case strings.HasPrefix(t, "\n"):
			return strings.TrimLeft(t[1:], " \t\r\n"), true
		case strings.HasPrefix(t, "\r\n"):
			return strings.TrimLeft(t[2:], " \t\r\n"), true
		case t == "":
			// Bare export with no trailing command still technically valid shell.
			return "", true
		default:
			return "", false
		}
	}

	// Inline env assignment requires whitespace separating <VAR>_CTX=<val> and <command>.
	if len(afterVal) == 0 {
		return "", true
	}
	if !isSpace(afterVal[0]) && afterVal[0] != '\n' && afterVal[0] != '\r' {
		return "", false
	}
	return strings.TrimLeft(afterVal, " \t\r\n"), true
}

func parseKVPayload(val string) (agent, session, label string, ok bool) {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return "", "", "", false
	}
	parts := strings.Split(trimmed, ";")
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		eq := strings.IndexByte(p, '=')
		if eq <= 0 {
			// Malformed segment (missing '=' or empty key).
			return "", "", "", false
		}
		k := strings.ToLower(strings.TrimSpace(p[:eq]))
		v := strings.TrimSpace(p[eq+1:])
		switch k {
		case "agent":
			agent = v
		case "session":
			session = v
		case "label":
			label = v
		}
	}
	if agent == "" {
		return "", "", "", false
	}
	return agent, session, label, true
}
