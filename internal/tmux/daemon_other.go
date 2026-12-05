//go:build !darwin && !windows

package tmux

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// processArgs reads pid's arguments the way ps does, kept apart so a path
// with spaces stays one argument. alive is false once pid has exited,
// reaped or not.
func processArgs(pid int) (args []string, alive bool) {
	cmdline, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		// A /proc mounted with hidepid shows another user's process as
		// missing. Only a process that still runs refuses a signal.
		return nil, errors.Is(unix.Kill(pid, 0), unix.EPERM)
	}
	// An exited process that is not yet reaped has no arguments left.
	if len(cmdline) == 0 {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00"), true
}
