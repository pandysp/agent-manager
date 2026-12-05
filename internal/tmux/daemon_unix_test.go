//go:build !windows

package tmux

import (
	"os"
	"os/exec"
	"slices"
	"testing"
)

func TestProcessArgsReadsTheArgumentsApart(t *testing.T) {
	if got, err := processArgs(os.Getpid()); err != nil || !slices.Equal(got, os.Args) {
		t.Fatalf("processArgs(self) = %q, %v; want %q", got, err, os.Args)
	}
}

// The walk ends at a process that exited since the listing, the way
// Claude Code's daemon can between the two reads, so reading one must fail.
func TestProcessArgsFailsForAnExitedProcess(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if got, err := processArgs(cmd.Process.Pid); err == nil {
		t.Fatalf("processArgs(exited) = %q, want an error", got)
	}
}
