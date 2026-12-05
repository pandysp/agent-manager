//go:build !darwin && !windows

package tmux

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// processArgs reads pid's arguments the way ps does, kept apart so a path
// with spaces stays one argument. An exited process that is not yet reaped
// reads as empty.
func processArgs(pid int) ([]string, error) {
	cmdline, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return nil, err
	}
	if len(cmdline) == 0 {
		return nil, fmt.Errorf("process %d has exited", pid)
	}
	return strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00"), nil
}
