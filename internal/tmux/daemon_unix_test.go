//go:build !windows

package tmux

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

func TestProcessArgsReadsTheArgumentsApart(t *testing.T) {
	if got, alive := processArgs(os.Getpid()); !alive || !slices.Equal(got, os.Args) {
		t.Fatalf("processArgs(self) = %q, %v; want %q, alive", got, alive, os.Args)
	}
}

// Claude Code's daemon can exit between the listing and the walk, and the
// walk ends there, whether or not the process was reaped yet.
func TestProcessArgsReportsAnExitedProcess(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if _, alive := processArgs(cmd.Process.Pid); alive {
		t.Fatal("processArgs(unreaped) is alive, want exited")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if _, alive := processArgs(cmd.Process.Pid); alive {
		t.Fatal("processArgs(reaped) is alive, want exited")
	}
}

// Another user's process, such as a sudo above the caller, still runs even
// when its arguments are out of reach, so the walk goes on past it.
func TestProcessArgsKeepsAnotherUsersProcessAlive(t *testing.T) {
	if _, alive := processArgs(1); !alive {
		t.Fatal("processArgs(1) is not alive")
	}
}
