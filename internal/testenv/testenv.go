// Package testenv holds test helpers shared across packages.
package testenv

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// SkipPOSIXShell skips a test whose fixture is a POSIX shell script, which
// Windows has no shell to run.
func SkipPOSIXShell(t testing.TB) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fixture is a POSIX shell script")
	}
}

// IsolateGit unsets the variables that bind git to one repository, as a
// hook or `git rebase --exec` exports them. Inherited, they point every git
// command a test runs in a temp dir at the developer's own repo instead.
// git names the variables itself, so a release that adds one is covered.
func IsolateGit() error {
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("git rev-parse --local-env-vars: %w", err)
	}
	for _, key := range strings.Fields(string(out)) {
		os.Unsetenv(key)
	}
	return nil
}

// IsolateTmux runs a test binary's suite with TMUX_TMPDIR pointed at a
// directory of its own, then kills whatever servers are still up there and
// removes the directory. tmux leaves its socket behind after kill-server, and
// the manager's attach and send locks sit beside it for good, so without this
// every test server stays as files in the user's own tmux directory. The
// directory lives under /tmp because a socket path must stay under about 100
// bytes, which the per-user temp directory on macOS nearly uses up. psmux on
// Windows keeps no sockets there; testfixture.Prepare isolates its data
// directory instead.
//
// A test binary that a pane runs again inherits the directory instead of
// making its own, because it has to reach the servers the outer run started.
func IsolateTmux(run func() int) int {
	if runtime.GOOS == "windows" || os.Getenv(tmuxIsolatedEnv) != "" {
		return run()
	}
	dir, err := os.MkdirTemp("/tmp", "amtmux")
	if err != nil {
		fmt.Fprintf(os.Stderr, "tmux test directory: %v\n", err)
		return 1
	}
	os.Setenv("TMUX_TMPDIR", dir)
	os.Setenv(tmuxIsolatedEnv, dir)
	code := run()
	if err := removeTmuxDir(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if code == 0 {
			code = 1
		}
	}
	return code
}

// tmuxIsolatedEnv marks a process started inside a run IsolateTmux set up.
const tmuxIsolatedEnv = "AGENT_MANAGER_TEST_TMUX_DIR"

// removeTmuxDir stops every server listening in dir before deleting it. A
// server whose socket is gone keeps running with no way to reach it.
func removeTmuxDir(dir string) error {
	sockets, err := filepath.Glob(filepath.Join(dir, "tmux-*", "*"))
	if err != nil {
		return fmt.Errorf("list tmux test sockets: %w", err)
	}
	for _, path := range sockets {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&os.ModeSocket == 0 {
			continue
		}
		// kill-server fails when the server already exited, which leaves only
		// the socket file for RemoveAll.
		exec.Command("tmux", "-S", path, "kill-server").Run()
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove tmux test directory: %w", err)
	}
	return nil
}
