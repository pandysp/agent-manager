package testenv

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestIsolateGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	bound := map[string]string{
		"GIT_DIR":        "/elsewhere/.git",
		"GIT_WORK_TREE":  "/elsewhere",
		"GIT_INDEX_FILE": "/elsewhere/.git/index",
		"GIT_COMMON_DIR": "/elsewhere/.git",
	}
	for key, value := range bound {
		t.Setenv(key, value)
	}
	t.Setenv("GIT_EDITOR", "true")
	if err := IsolateGit(); err != nil {
		t.Fatal(err)
	}
	left := map[string]string{}
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_EDITOR"} {
		if value, ok := os.LookupEnv(key); ok {
			left[key] = value
		}
	}
	if want := map[string]string{"GIT_EDITOR": "true"}; !maps.Equal(left, want) {
		t.Fatalf("environment after IsolateGit = %v, want %v", left, want)
	}
}

func TestIsolateGitReportsAFailedGit(t *testing.T) {
	SkipPOSIXShell(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	err := IsolateGit()
	if want := "git rev-parse --local-env-vars: exit status 3"; err == nil || err.Error() != want {
		t.Fatalf("IsolateGit() = %v, want %s", err, want)
	}
}

func TestIsolateGitWithoutGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GIT_DIR", "/elsewhere/.git")
	if err := IsolateGit(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("GIT_DIR"); got != "/elsewhere/.git" {
		t.Fatalf("GIT_DIR = %q, want it left alone", got)
	}
}

func TestIsolateTmuxRemovesItsServersAndDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("psmux keeps no sockets in TMUX_TMPDIR")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	t.Setenv("TMUX_TMPDIR", "")
	t.Setenv(tmuxIsolatedEnv, "")
	var dir, pid string
	code := IsolateTmux(func() int {
		dir = os.Getenv("TMUX_TMPDIR")
		if out, err := exec.Command("tmux", "-L", "amisolate", "new-session", "-d", "sleep", "60").CombinedOutput(); err != nil {
			t.Errorf("start tmux: %v: %s", err, out)
			return 1
		}
		out, err := exec.Command("tmux", "-L", "amisolate", "display-message", "-p", "#{pid}").Output()
		if err != nil {
			t.Errorf("server pid: %v", err)
			return 1
		}
		pid = strings.TrimSpace(string(out))
		return 0
	})
	if code != 0 {
		t.Fatalf("IsolateTmux = %d, want 0", code)
	}
	if !strings.HasPrefix(dir, "/tmp/") {
		t.Fatalf("TMUX_TMPDIR = %q, want a directory under /tmp", dir)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s still exists after the run: %v", dir, err)
	}
	// With its socket gone a surviving server could no longer be reached, so
	// look for its process instead. kill-server returns before it exits.
	for deadline := time.Now().Add(5 * time.Second); exec.Command("kill", "-0", pid).Run() == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("tmux server %s survived the run", pid)
		}
	}
}

func TestIsolateTmuxKeepsTheDirectoryARunAboveItMade(t *testing.T) {
	t.Setenv("TMUX_TMPDIR", "/tmp/outer-run")
	t.Setenv(tmuxIsolatedEnv, "/tmp/outer-run")
	var dir string
	IsolateTmux(func() int {
		dir = os.Getenv("TMUX_TMPDIR")
		return 0
	})
	if dir != "/tmp/outer-run" {
		t.Fatalf("TMUX_TMPDIR in a nested run = %q, want the outer run's /tmp/outer-run", dir)
	}
}
