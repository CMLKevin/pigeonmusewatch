package tui

import (
	"os"
	"regexp"
	"strings"

	"github.com/CMLKevin/pigeonmusewatch/internal/events"
)

// FilterQuery represents a parsed power-user filter/search expression.
// Supported syntax:
//   agent:<substr>
//   session:<substr>
//   stream:<substr>
//   class:<substr>
//   status:<running|ok|fail|failed|closed>
//   re:<pattern> or /<pattern>/
//   free text terms (case-insensitive match across command, metadata, and captured output)
type FilterQuery struct {
	Raw      string
	Agents   []string
	Sessions []string
	Streams  []string
	Classes  []string
	Statuses []string
	Terms    []string
	Regexes  []*regexp.Regexp
	RegexErr string
}

// ParseQuery parses a query string into a FilterQuery.
func ParseQuery(raw string) FilterQuery {
	q := FilterQuery{Raw: strings.TrimSpace(raw)}
	if q.Raw == "" {
		return q
	}
	tokens := splitQueryTokens(q.Raw)
	for _, tok := range tokens {
		if tok == "" {
			continue
		}
		if len(tok) >= 2 && strings.HasPrefix(tok, "/") && strings.HasSuffix(tok, "/") {
			pat := tok[1 : len(tok)-1]
			if pat != "" {
				re, err := regexp.Compile("(?i)" + pat)
				if err != nil {
					q.RegexErr = err.Error()
				} else {
					q.Regexes = append(q.Regexes, re)
				}
			}
			continue
		}
		if colon := strings.IndexByte(tok, ':'); colon > 0 {
			key := strings.ToLower(tok[:colon])
			val := strings.Trim(tok[colon+1:], `"'`)
			if val == "" {
				continue
			}
			switch key {
			case "agent", "a":
				q.Agents = append(q.Agents, strings.ToLower(val))
				continue
			case "session", "sess":
				q.Sessions = append(q.Sessions, strings.ToLower(val))
				continue
			case "stream":
				q.Streams = append(q.Streams, strings.ToLower(val))
				continue
			case "class", "c":
				q.Classes = append(q.Classes, strings.ToLower(val))
				continue
			case "status", "st":
				s := strings.ToLower(val)
				if s == "fail" {
					s = "failed"
				}
				q.Statuses = append(q.Statuses, s)
				continue
			case "re", "regex":
				re, err := regexp.Compile("(?i)" + val)
				if err != nil {
					q.RegexErr = err.Error()
				} else {
					q.Regexes = append(q.Regexes, re)
				}
				continue
			}
		}
		q.Terms = append(q.Terms, strings.ToLower(strings.Trim(tok, `"'`)))
	}
	return q
}

// Empty returns true if the query has no active predicates.
func (q FilterQuery) Empty() bool {
	return len(q.Agents) == 0 &&
		len(q.Sessions) == 0 &&
		len(q.Streams) == 0 &&
		len(q.Classes) == 0 &&
		len(q.Statuses) == 0 &&
		len(q.Terms) == 0 &&
		len(q.Regexes) == 0
}

// OutputSearchCache caches capped captured output snippets by path+size so
// searching across captured stdout/stderr stays fast with thousands of records.
type OutputSearchCache struct {
	entries map[string]outputCacheEntry
}

type outputCacheEntry struct {
	size int64
	text string
}

func NewOutputSearchCache() *OutputSearchCache {
	return &OutputSearchCache{entries: make(map[string]outputCacheEntry)}
}

const maxSearchOutputBytes = 256 * 1024

func (c *OutputSearchCache) read(path string) string {
	if path == "" || c == nil {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return ""
	}
	if entry, ok := c.entries[path]; ok && entry.size == info.Size() {
		return entry.text
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	n := info.Size()
	if n > maxSearchOutputBytes {
		n = maxSearchOutputBytes
	}
	buf := make([]byte, n)
	nr, _ := f.Read(buf)
	text := string(buf[:nr])
	c.entries[path] = outputCacheEntry{size: info.Size(), text: text}
	return text
}

// Matches tests whether a CommandRecord satisfies the FilterQuery.
func (q FilterQuery) Matches(rec *events.CommandRecord, logDir string, cache *OutputSearchCache) bool {
	if q.Empty() {
		return true
	}

	if len(q.Agents) > 0 {
		matched := false
		a := strings.ToLower(rec.Agent)
		for _, want := range q.Agents {
			if strings.Contains(a, want) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if len(q.Sessions) > 0 {
		matched := false
		s := strings.ToLower(rec.Session)
		for _, want := range q.Sessions {
			if strings.Contains(s, want) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if len(q.Streams) > 0 {
		matched := false
		st := strings.ToLower(rec.Stream)
		for _, want := range q.Streams {
			if strings.Contains(st, want) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if len(q.Classes) > 0 {
		matched := false
		cl := strings.ToLower(rec.Class)
		for _, want := range q.Classes {
			if strings.Contains(cl, want) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if len(q.Statuses) > 0 {
		matched := false
		st := string(rec.Status())
		for _, want := range q.Statuses {
			if st == want {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if len(q.Terms) > 0 || len(q.Regexes) > 0 {
		meta := strings.Join([]string{
			rec.ID,
			rec.Command,
			rec.Label,
			rec.Agent,
			rec.Session,
			rec.Stream,
			rec.Class,
			rec.RemoteIP,
		}, "\n")
		metaLower := strings.ToLower(meta)

		var outLoaded bool
		var outCombined string
		var outLower string
		loadOutput := func() {
			if outLoaded {
				return
			}
			outLoaded = true
			if logDir == "" || cache == nil {
				return
			}
			so := cache.read(rec.LiveStdoutPath(logDir))
			se := cache.read(rec.LiveStderrPath(logDir))
			if so != "" || se != "" {
				outCombined = so + "\n" + se
				outLower = strings.ToLower(outCombined)
			}
		}

		for _, term := range q.Terms {
			if strings.Contains(metaLower, term) {
				continue
			}
			loadOutput()
			if !strings.Contains(outLower, term) {
				return false
			}
		}

		for _, re := range q.Regexes {
			if re.MatchString(meta) {
				continue
			}
			loadOutput()
			if !re.MatchString(outCombined) {
				return false
			}
		}
	}

	return true
}

func splitQueryTokens(s string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		if ch == ' ' || ch == '\t' {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(ch)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
