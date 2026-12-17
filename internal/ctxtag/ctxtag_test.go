package ctxtag

import "testing"

func TestParseInlineQuoted(t *testing.T) {
	cmd := `AGENT_CTX="agent=main-agent;session=main-chat;label=check repository status" git status -sb`
	got := Parse(cmd)
	if !got.Tagged {
		t.Fatalf("expected Tagged=true")
	}
	if got.Agent != "main-agent" {
		t.Errorf("agent=%q, want main-agent", got.Agent)
	}
	if got.Session != "main-chat" {
		t.Errorf("session=%q, want main-chat", got.Session)
	}
	if got.Label != "check repository status" {
		t.Errorf("label=%q, want check repository status", got.Label)
	}
	if got.StrippedCommand != "git status -sb" {
		t.Errorf("stripped=%q", got.StrippedCommand)
	}
}

func TestParseExportForm(t *testing.T) {
	cmd := `export AGENT_CTX="agent=worker-2;session=run-99;label=build & test"; cd /Users/you/project && go test ./...`
	got := Parse(cmd)
	if !got.Tagged {
		t.Fatalf("expected Tagged=true")
	}
	if got.Agent != "worker-2" || got.Session != "run-99" || got.Label != "build & test" {
		t.Errorf("unexpected parsed fields: %+v", got)
	}
	if got.StrippedCommand != "cd /Users/you/project && go test ./..." {
		t.Errorf("stripped=%q", got.StrippedCommand)
	}
}

func TestParseCustomCtxPrefixCompatibility(t *testing.T) {
	// Any uppercase <NAME>_CTX= with a valid agent=... payload is accepted
	// for backward compatibility and custom agent naming.
	got := Parse(`MUSE_CTX="agent=muse-main;session=s7;label=list files" ls -la`)
	if !got.Tagged || got.Agent != "muse-main" || got.Session != "s7" || got.Label != "list files" || got.StrippedCommand != "ls -la" {
		t.Fatalf("custom *_CTX parse failed: %+v", got)
	}

	gotExport := Parse(`export CUSTOM_BOT_CTX="agent=bot-1;session=s8;label=check"; uname -a`)
	if !gotExport.Tagged || gotExport.Agent != "bot-1" || gotExport.Session != "s8" || gotExport.StrippedCommand != "uname -a" {
		t.Fatalf("custom export *_CTX parse failed: %+v", gotExport)
	}

	// Unrelated *_CTX variables without agent=... still fail open as untagged.
	unrelated := Parse(`SSL_CTX=1 curl -s https://example.com`)
	if unrelated.Tagged || unrelated.Agent != UntaggedAgent {
		t.Fatalf("unrelated *_CTX should remain untagged, got %+v", unrelated)
	}
}

func TestParseSingleQuotedAndUnquoted(t *testing.T) {
	got1 := Parse(`AGENT_CTX='agent=sub-a;session=s1;label=check=ok' echo hi`)
	if !got1.Tagged || got1.Agent != "sub-a" || got1.Label != "check=ok" || got1.StrippedCommand != "echo hi" {
		t.Fatalf("single-quoted parse failed: %+v", got1)
	}

	got2 := Parse(`AGENT_CTX=agent=bot;session=s2 ls -la`)
	if !got2.Tagged || got2.Agent != "bot" || got2.Session != "s2" || got2.StrippedCommand != "ls -la" {
		t.Fatalf("unquoted parse failed: %+v", got2)
	}
}

func TestParseMalformedFailOpen(t *testing.T) {
	cases := []string{
		`AGENT_CTX="justgarbage" echo hello`,
		`AGENT_CTX="session=only-no-agent" echo hello`,
		`AGENT_CTX="unterminated echo hello`,
		`export AGENT_CTX="agent=a;badsegment"; echo hello`,
		`agent_ctx="agent=lowercase" echo hello`,
		`_CTX="agent=leading-underscore" echo hello`,
		`echo plain command`,
	}
	for _, c := range cases {
		got := Parse(c)
		if got.Tagged {
			t.Errorf("expected Tagged=false for %q, got %+v", c, got)
		}
		if got.Agent != UntaggedAgent {
			t.Errorf("expected agent=%q for %q, got %q", UntaggedAgent, c, got.Agent)
		}
		if got.StrippedCommand != c {
			t.Errorf("expected unchanged StrippedCommand for %q, got %q", c, got.StrippedCommand)
		}
	}
}

func TestDeriveStreamFallback(t *testing.T) {
	cases := map[string]string{
		"cd /Users/you/pigeonmusewatch && go test ./...": "pigeonmusewatch",
		"tmux list-sessions":                             "tmux",
		"git status -sb":                                 "git",
		"docker ps -a":                                   "docker",
		"uname -a":                                       "general",
	}
	for cmd, want := range cases {
		got := Parse(cmd)
		if got.Agent != UntaggedAgent {
			t.Errorf("%q: expected untagged, got %q", cmd, got.Agent)
		}
		if got.Stream != want {
			t.Errorf("%q: stream=%q, want %q", cmd, got.Stream, want)
		}
	}
}
