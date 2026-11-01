//go:build unix

package remote

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// helperPID reads the pid a script echoed for the child it left holding
// the pipe, and ends that child when the test does.
func helperPID(t *testing.T, stdout []byte) int {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(string(stdout)))
	if err != nil {
		t.Fatalf("script printed %q", stdout)
	}
	t.Cleanup(func() { syscall.Kill(pid, syscall.SIGKILL) })
	return pid
}

// A ProxyCommand helper outlives a killed ssh; the deadline ends the whole
// process group rather than waiting on the helper's copy of the pipe.
func TestRunSSHDeadlineEndsTheProcessGroup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	stdout, _, err := runSSH(ctx, []string{"sh", "-c", "sleep 10 & echo $!; sleep 10"})
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("call outlived its deadline by %v", elapsed-200*time.Millisecond)
	}
	if err == nil {
		t.Fatal("a call killed at its deadline succeeded")
	}
	pid := helperPID(t, stdout)
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("helper %d survived the deadline", pid)
		}
	}
}

// ssh has exited and its answer is whole, but a helper outside its control
// still holds the pipe.
func TestRunSSHStopsWaitingForAPipeAfterSSHExits(t *testing.T) {
	start := time.Now()
	stdout, _, err := runSSH(context.Background(), []string{"sh", "-c", "sleep 10 & echo $!"})
	if elapsed := time.Since(start); elapsed > waitDelay+time.Second {
		t.Fatalf("call waited %v on a pipe held after ssh exited", elapsed)
	}
	if err != nil {
		t.Fatalf("a whole answer failed: %v", err)
	}
	helperPID(t, stdout)
}

func TestSSHArgv(t *testing.T) {
	c := New("/profile")
	got := c.sshArgv("me@gpu", false, remoteCommand(program(Connection{}), []string{"snapshot", "--json"}))
	want := []string{
		"ssh",
		"-o", "BatchMode=yes",
		"-o", "ForwardAgent=no",
		"-o", "ForwardX11=no",
		"-o", "ClearAllForwardings=yes",
		"-o", "ConnectTimeout=5",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=2",
		"-o", "ControlMaster=auto",
		"-o", "ControlPersist=60",
		"-o", "ControlPath=" + filepath.Join(c.controlDir, "%C"),
		"-T",
		"me@gpu",
		`exec "$SHELL" -lc 'printf %s '\''` + "\x1eagent-manager\x1e" +
			`'\''; exec '\''agent-manager'\'' '\''snapshot'\'' '\''--json'\'''`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("argv:\n got %q\nwant %q", got, want)
	}
}

// The host's review and editor keys leave their request on its tmux server
// and detach. The attach takes the request back, so the host's own manager
// never carries it out, and reports it in its exit status; any other end
// keeps tmux's own status.
func TestAttachScriptTakesBackTheHostsRequest(t *testing.T) {
	dir := t.TempDir()
	unset := filepath.Join(dir, "unset")
	fake := "#!/bin/sh\n" +
		"case \"$*\" in\n" +
		"*attach-session*) exit \"$ATTACH_STATUS\";;\n" +
		"*display-message*) echo 'latest 80 24';;\n" +
		"*show-options*) printf '%s\\n' \"$REQUEST\";;\n" +
		"*set-option*) touch \"$UNSET\";;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		request, status string
		key             string
		code            int
	}{
		{"review", "0", "review", 0},
		{"editor", "0", "editor", 0},
		{"", "0", "", 0},
		{"", "1", "", 1},
	} {
		os.Remove(unset)
		cmd := exec.Command("/bin/sh", "-c", attachScript("ab12"))
		cmd.Env = append(os.Environ(), "PATH="+dir+":/usr/bin:/bin", "REQUEST="+tc.request, "ATTACH_STATUS="+tc.status, "UNSET="+unset)
		key, err := AttachKey(cmd.Run())
		code := 0
		var exited *exec.ExitError
		if errors.As(err, &exited) {
			code = exited.ExitCode()
		}
		if key != tc.key || code != tc.code {
			t.Errorf("request %q, attach status %s: key %q, exit %d; want %q, %d", tc.request, tc.status, key, code, tc.key, tc.code)
		}
		if _, err := os.Stat(unset); (err == nil) != (tc.request != "") {
			t.Errorf("request %q: unset ran = %v", tc.request, err == nil)
		}
	}
}

// The host's manager pins each window to its preview's size. An attach over
// SSH lets the window follow the client while it is attached, so tmux draws
// no dotted overlay around it and clips nothing on its right, and puts the
// pin back after, so the host's preview finds the window as it left it.
func TestAttachScriptFitsTheWindowToTheClientAndRepinsIt(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	// A socket path past 104 bytes sends tmux to the default socket, and
	// t.TempDir is too long on macOS.
	dir, err := os.MkdirTemp("/tmp", "amra")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX_TMPDIR", dir)
	os.Unsetenv("TMUX")
	tmux := func(socket string, args ...string) string {
		t.Helper()
		out, err := exec.Command("tmux", append([]string{"-L", socket}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("tmux -L %s %v: %v: %s", socket, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() {
		exec.Command("tmux", "-L", "outer", "kill-server").Run()
		exec.Command("tmux", "-L", "agentmgr", "kill-server").Run()
		os.RemoveAll(dir)
	})
	tmux("agentmgr", "new-session", "-d", "-s", "am_ab12", "-x", "100", "-y", "30", "cat")
	tmux("agentmgr", "resize-window", "-t", "am_ab12:^", "-x", "60", "-y", "20")
	window := func() string {
		return tmux("agentmgr", "display-message", "-p", "-t", "am_ab12:^", "#{window-size} #{window_width}x#{window_height}")
	}
	waitFor := func(want string) {
		t.Helper()
		got := ""
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if got = window(); got == want {
				return
			}
		}
		t.Fatalf("window = %q, want %q", got, want)
	}

	// The outer server is the user's terminal: 120x40, with the host
	// session's status line taking one row of it.
	tmux("outer", "new-session", "-d", "-x", "120", "-y", "40", "sh", "-c", "("+attachScript("ab12")+"); echo attach-ended; exec cat")
	waitFor("latest 120x39")

	tmux("agentmgr", "detach-client", "-s", "am_ab12")
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(tmux("outer", "capture-pane", "-p"), "attach-ended"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the attach never ended")
		}
	}
	waitFor("manual 60x20")
}
