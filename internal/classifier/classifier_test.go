package classifier

import "testing"

func TestClassifyDefault(t *testing.T) {
	tests := []struct {
		name        string
		cmd         string
		interactive bool
		want        string
	}{
		{"cat redirect", "cat > /tmp/script.py", false, ClassFileWrite},
		{"heredoc with python inside", "cat << 'EOF' > /tmp/run.py\npython3 -c 'print(1)'\nEOF", false, ClassFileWrite},
		{"tee write", "echo hello | tee /tmp/out.txt", false, ClassFileWrite},
		{"cd then cat read", "cd /Users/you/pigeonmusewatch && cat README.md", false, ClassFileRead},
		{"ls", "ls -la ~/workspace/demo", false, ClassFileRead},
		{"python3", "python3 -c 'print(42)'", false, ClassPython},
		{"cd then uv run", "cd ~/proj && uv run pytest", false, ClassPython},
		{"shell script", "bash scripts/install.sh", false, ClassShellScript},
		{"interactive empty", "", true, ClassShellScript},
		{"git status", "cd ~/pigeonmusewatch && git status -sb", false, ClassGit},
		{"curl", "curl -fsSL https://example.com", false, ClassNetwork},
		{"ssh", "ssh user@host uptime", false, ClassNetwork},
		{"pgrep", "pgrep -fl nginx", false, ClassProcessControl},
		{"launchctl", "launchctl list | grep com.apple", false, ClassProcessControl},
		{"nohup", "nohup python3 worker.py >/tmp/w.log 2>&1 &", false, ClassProcessControl},
		{"brew", "brew install go", false, ClassPackage},
		{"pip3", "pip3 install requests", false, ClassPackage},
		{"osascript", `osascript -e 'display notification "hi"'`, false, ClassGUI},
		{"screencapture", "screencapture /tmp/screen.png", false, ClassGUI},
		{"tmux", "tmux ls", false, ClassTmux},
		{"other", "date +%s", false, ClassOther},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyDefault(tc.cmd, tc.interactive)
			if got != tc.want {
				t.Errorf("ClassifyDefault(%q) = %q, want %q", tc.cmd, got, tc.want)
			}
		})
	}
}

func TestAddCustomRule(t *testing.T) {
	c := Default()
	c.AddRule(Rule{
		Class: "custom-db",
		Match: func(full, primary string) bool {
			return firstWord(primary) == "psql"
		},
	})
	if got := c.Classify("psql -c 'select 1'", false); got != "custom-db" {
		t.Fatalf("got %q, want custom-db", got)
	}
}

func TestHumanize(t *testing.T) {
	got := Humanize("cat > /tmp/deploy.py", ClassFileWrite, false)
	if got != "Writing /tmp/deploy.py" {
		t.Errorf("Humanize file-write = %q", got)
	}
	got2 := Humanize("", ClassShellScript, true)
	if got2 != "Interactive login shell" {
		t.Errorf("Humanize interactive = %q", got2)
	}
}
