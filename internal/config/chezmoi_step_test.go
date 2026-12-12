package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const sessionClosedMsg = "1Password session closed: run op-login first, then rerun this step"

// chezmoiScript returns the embedded chezmoi step's run script.
func chezmoiScript(t *testing.T) string {
	t.Helper()
	defs, err := loadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range defs {
		if d.Key == "chezmoi" {
			if len(d.Run) != 1 {
				t.Fatalf("chezmoi run = %d commands, want 1", len(d.Run))
			}
			return d.Run[0]
		}
	}
	t.Fatal("chezmoi step not found")
	return ""
}

// runChezmoi runs the script with fake tools on PATH. tools maps a command name
// to its exit code; each fake prints "<name> <args>". It returns output and error.
func runChezmoi(t *testing.T, tools map[string]int, env ...string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh required")
	}
	dir := t.TempDir()
	for name, code := range tools {
		body := "#!/bin/sh\necho \"" + name + " $*\"\nexit " + string(rune('0'+code)) + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sh, _ := exec.LookPath("sh")
	cmd := exec.Command(sh, "-c", chezmoiScript(t))
	// Keep /usr/bin:/bin for sh builtins' helpers, but fakes come first.
	cmd.Env = append([]string{"PATH=" + dir + ":/usr/bin:/bin"}, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestChezmoiStep_RunsChezmoiUpdateWithoutCzm(t *testing.T) {
	out, err := runChezmoi(t, map[string]int{"czp": 0, "chezmoi": 0})
	if err != nil || !strings.Contains(out, "chezmoi update") || strings.Contains(out, "czp") {
		t.Errorf("want chezmoi update only, got %q (err %v)", out, err)
	}
}

func TestChezmoiStep_PrefersCzm(t *testing.T) {
	out, err := runChezmoi(t, map[string]int{"czm": 0, "chezmoi": 0})
	if err != nil || !strings.Contains(out, "czm update") || strings.Contains(out, "chezmoi update") {
		t.Errorf("want czm update only, got %q (err %v)", out, err)
	}
}

func TestChezmoiStep_CzmFailurePropagates(t *testing.T) {
	if _, err := runChezmoi(t, map[string]int{"czm": 1, "chezmoi": 0}); err == nil {
		t.Error("czm failure must fail the step")
	}
}

func TestChezmoiStep_SessionClosedSkips(t *testing.T) {
	out, err := runChezmoi(t, map[string]int{"chezmoi": 0, "op": 1}, "OP_SERVICE_ACCOUNT_TOKEN=op-session-file")
	if err != nil {
		t.Fatalf("closed session must exit 0, got %v (%q)", err, out)
	}
	if !strings.Contains(out, sessionClosedMsg) || strings.Contains(out, "chezmoi update") {
		t.Errorf("want skip message and no update, got %q", out)
	}
}

func TestChezmoiStep_SessionOpenRuns(t *testing.T) {
	out, err := runChezmoi(t, map[string]int{"chezmoi": 0, "op": 0}, "OP_SERVICE_ACCOUNT_TOKEN=op-session-file")
	if err != nil || !strings.Contains(out, "chezmoi update") {
		t.Errorf("want chezmoi update, got %q (err %v)", out, err)
	}
}

func TestChezmoiStep_NoSessionModeIgnoresOp(t *testing.T) {
	// op fails, but session mode is off, so the step must still run.
	out, err := runChezmoi(t, map[string]int{"chezmoi": 0, "op": 1})
	if err != nil || !strings.Contains(out, "chezmoi update") {
		t.Errorf("want chezmoi update, got %q (err %v)", out, err)
	}
}

func TestChezmoiStep_UpdateFailurePropagates(t *testing.T) {
	if _, err := runChezmoi(t, map[string]int{"chezmoi": 1}); err == nil {
		t.Error("chezmoi failure must fail the step")
	}
}

// runWithOpLogin runs the script with a stateful fake op: "op whoami" succeeds
// only once the fake op-login (exit code loginCode, or absent if < 0) has
// created a marker file with success.
func runWithOpLogin(t *testing.T, loginCode int, env ...string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh required")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "session")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("op", "[ -e '"+marker+"' ]\n")
	write("chezmoi", "echo \"chezmoi $*\"\n")
	if loginCode >= 0 {
		body := "echo op-login ran\n"
		if loginCode == 0 {
			body += "touch '" + marker + "'\n"
		}
		write("op-login", body+"exit "+string(rune('0'+loginCode))+"\n")
	}
	sh, _ := exec.LookPath("sh")
	cmd := exec.Command(sh, "-c", chezmoiScript(t))
	cmd.Env = append([]string{"PATH=" + dir + ":/usr/bin:/bin", "OP_SERVICE_ACCOUNT_TOKEN=op-session-file"}, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestChezmoiStep_OpLoginSuccessContinues(t *testing.T) {
	out, err := runWithOpLogin(t, 0, "UPALL_INTERACTIVE=1")
	if err != nil || !strings.Contains(out, "op-login ran") || !strings.Contains(out, "chezmoi update") || strings.Contains(out, sessionClosedMsg) {
		t.Errorf("want op-login then chezmoi update, got %q (err %v)", out, err)
	}
}

func TestChezmoiStep_OpLoginFailureKeepsHint(t *testing.T) {
	out, err := runWithOpLogin(t, 1, "UPALL_INTERACTIVE=1")
	if err != nil || !strings.Contains(out, "op-login ran") || !strings.Contains(out, sessionClosedMsg) || strings.Contains(out, "chezmoi update") {
		t.Errorf("want hint, exit 0, no update, got %q (err %v)", out, err)
	}
}

func TestChezmoiStep_OpLoginMissingKeepsHint(t *testing.T) {
	out, err := runWithOpLogin(t, -1, "UPALL_INTERACTIVE=1")
	if err != nil || !strings.Contains(out, sessionClosedMsg) || strings.Contains(out, "chezmoi update") {
		t.Errorf("want hint, exit 0, no update, got %q (err %v)", out, err)
	}
}

func TestChezmoiStep_OpLoginSkippedWhenNotInteractive(t *testing.T) {
	// Plain mode: nobody can answer the prompt, so op-login must not run.
	out, err := runWithOpLogin(t, 0)
	if err != nil || strings.Contains(out, "op-login ran") || !strings.Contains(out, sessionClosedMsg) {
		t.Errorf("want hint without running op-login, got %q (err %v)", out, err)
	}
}
