//go:build !darwin && !windows

package tmux

import (
	"os"
	"strconv"
	"strings"
)

// processArgs reads pid's arguments the way ps does, kept apart so a path
// with spaces stays one argument. A process that is gone or out of reach
// has none, and the walk goes on past it.
func processArgs(pid int) []string {
	cmdline, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil || len(cmdline) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00")
}
