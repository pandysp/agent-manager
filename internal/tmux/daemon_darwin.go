package tmux

import (
	"bytes"
	"encoding/binary"
	"strings"

	"golang.org/x/sys/unix"
)

// processArgs reads pid's arguments the way ps does, kept apart so a path
// with spaces stays one argument. A process that is gone or out of reach
// has none, and the walk goes on past it.
func processArgs(pid int) []string {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(buf) < 4 {
		return nil
	}
	argc := int(binary.NativeEndian.Uint32(buf))
	// The executable path comes first, padded with NULs, then the arguments.
	path, rest, found := bytes.Cut(buf[4:], []byte{0})
	if !found || len(path) == 0 {
		return nil
	}
	args := strings.SplitN(string(bytes.TrimLeft(rest, "\x00")), "\x00", argc+1)
	if len(args) < argc {
		return nil
	}
	return args[:argc]
}
