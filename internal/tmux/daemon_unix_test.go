//go:build !windows

package tmux

import (
	"os"
	"slices"
	"testing"
)

func TestProcessArgsReadsTheArgumentsApart(t *testing.T) {
	if got := processArgs(os.Getpid()); !slices.Equal(got, os.Args) {
		t.Fatalf("processArgs(self) = %q, want %q", got, os.Args)
	}
}
