package tmux

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"golang.org/x/sys/unix"
)

// processArgs reads pid's arguments the way ps does, kept apart so a path
// with spaces stays one argument.
func processArgs(pid int) ([]string, error) {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, fmt.Errorf("arguments of process %d: %w", pid, err)
	}
	if len(buf) < 4 {
		return nil, fmt.Errorf("arguments of process %d: %d bytes", pid, len(buf))
	}
	argc := int(binary.NativeEndian.Uint32(buf))
	// The executable path comes first, padded with NULs, then the arguments.
	_, rest, found := bytes.Cut(buf[4:], []byte{0})
	args := strings.SplitN(string(bytes.TrimLeft(rest, "\x00")), "\x00", argc+1)
	if !found || len(args) < argc {
		return nil, fmt.Errorf("arguments of process %d: %d of %d", pid, len(args), argc)
	}
	return args[:argc], nil
}
