package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func claudeScript(t *testing.T) string {
	t.Helper()
	defs, err := loadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range defs {
		if d.Key == "claude" {
			if len(d.Run) != 1 {
				t.Fatalf("claude run = %d commands, want 1", len(d.Run))
			}
			return d.Run[0]
		}
	}
	t.Fatal("claude step not found")
	return ""
}

const fakePluginList = `[{"id":"a@m","scope":"user"},{"id":"b@m","scope":"project"},{"id":"a@m","scope":"user"},{"id":"c@m","scope":"user"},{"id":"cc-plugin-telemetry@builtin","scope":"user"}]`

// runClaude runs the script with a fake claude. failID makes `plugin update <failID>` exit 1.
// withJQ links the real jq into the fake PATH.
func runClaude(t *testing.T, withJQ bool, failID string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh required")
	}
	dir := t.TempDir()
	fake := `#!/bin/sh
case "$*" in
  "plugin list --json") echo '` + fakePluginList + `' ;;
  *) echo "claude $*" ;;
esac
case "$*" in
  "plugin update ` + failID + ` --scope user") [ -n "` + failID + `" ] && exit 1 ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	if withJQ {
		jq, err := exec.LookPath("jq")
		if err != nil {
			t.Skip("jq required")
		}
		if err := os.Symlink(jq, filepath.Join(dir, "jq")); err != nil {
			t.Fatal(err)
		}
	}
	// PATH holds only the fakes and sort, so "no jq" is real.
	sort, err := exec.LookPath("sort")
	if err != nil {
		t.Skip("sort required")
	}
	if err := os.Symlink(sort, filepath.Join(dir, "sort")); err != nil {
		t.Fatal(err)
	}
	sh, _ := exec.LookPath("sh")
	cmd := exec.Command(sh, "-c", claudeScript(t))
	cmd.Env = []string{"PATH=" + dir}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestClaudeStep_UpdatesMarketplaceAndUserPlugins(t *testing.T) {
	out, err := runClaude(t, true, "")
	if err != nil {
		t.Fatalf("err %v: %s", err, out)
	}
	for _, want := range []string{"claude update", "claude plugin marketplace update", "claude plugin update a@m --scope user", "claude plugin update c@m --scope user"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, "b@m") && strings.Contains(out, "plugin update b@m") {
		t.Errorf("project-scope plugin updated: %q", out)
	}
	if strings.Contains(out, "@builtin") {
		t.Errorf("built-in plugin updated: %q", out)
	}
	if n := strings.Count(out, "plugin update a@m"); n != 1 {
		t.Errorf("a@m updated %d times, want 1", n)
	}
}

func TestClaudeStep_ContinuesAfterPluginFailureAndFails(t *testing.T) {
	out, err := runClaude(t, true, "a@m")
	if err == nil {
		t.Errorf("want non-zero exit, got none: %q", out)
	}
	if !strings.Contains(out, "plugin update c@m --scope user") {
		t.Errorf("c@m not updated after a@m failed: %q", out)
	}
}

func TestClaudeStep_SkipsPluginsWithoutJQ(t *testing.T) {
	out, err := runClaude(t, false, "")
	if err != nil || !strings.Contains(out, "jq not found") || strings.Contains(out, "claude plugin") {
		t.Errorf("want skip warning only, got %q (err %v)", out, err)
	}
}
