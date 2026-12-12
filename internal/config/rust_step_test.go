package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func rustCargoCommand(t *testing.T) string {
	t.Helper()
	defs, err := loadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range defs {
		if d.Key == "rust" {
			if len(d.Run) != 3 || d.Run[0] != "rustup self update" || d.Run[1] != "rustup update" {
				t.Fatalf("unexpected rust run: %q", d.Run)
			}
			return d.Run[2]
		}
	}
	t.Fatal("rust step not found")
	return ""
}

// runRustCargo runs the cargo command with a PATH that holds only the fakes.
// withUpdate adds a fake cargo-install-update; exitCode is its exit status.
func runRustCargo(t *testing.T, withUpdate bool, exitCode string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh required")
	}
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Fake cargo dispatches `install-update` to cargo-install-update, like the real one.
	write("cargo", "shift; exec cargo-install-update \"$@\"\n")
	if withUpdate {
		write("cargo-install-update", "echo \"cargo-install-update $*\"\nexit "+exitCode+"\n")
	}
	sh, _ := exec.LookPath("sh")
	cmd := exec.Command(sh, "-c", rustCargoCommand(t))
	cmd.Env = []string{"PATH=" + dir}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestRustStep_RunsCargoInstallUpdateWhenInstalled(t *testing.T) {
	out, err := runRustCargo(t, true, "0")
	if err != nil || !strings.Contains(out, "cargo-install-update -a") || strings.Contains(out, "skipping") {
		t.Errorf("want cargo-install-update run, got %q (err %v)", out, err)
	}
}

func TestRustStep_FailsWhenCargoInstallUpdateFails(t *testing.T) {
	out, err := runRustCargo(t, true, "1")
	if err == nil {
		t.Errorf("want non-zero exit, got none: %q", out)
	}
}

func TestRustStep_SkipsCargoInstallUpdateWhenMissing(t *testing.T) {
	out, err := runRustCargo(t, false, "0")
	if err != nil || !strings.Contains(out, "skipping") {
		t.Errorf("want skip line and exit 0, got %q (err %v)", out, err)
	}
}
