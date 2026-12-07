package presentation

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/cellbuf"
)

// CaptureRows splits a capture-pane -e into rows that each paint on their
// own. tmux writes an SGR only where the pen changes, and its pen runs on
// from one row into the next, so a background that fills several rows is
// written once, on the first. Each row here starts with the pen the rows
// above it left on, so a window cut from the middle keeps its colors.
func CaptureRows(capture string) []string {
	rows := strings.Split(strings.TrimSuffix(capture, "\n"), "\n")
	parser := ansi.GetParser()
	defer ansi.PutParser(parser)
	var pen cellbuf.Style
	for i, row := range rows {
		carried := ""
		if !pen.Empty() {
			carried = pen.Sequence()
		}
		var state byte
		for rest := row; rest != ""; {
			seq, _, n, next := ansi.DecodeSequence(rest, state, parser)
			if ansi.HasCsiPrefix(seq) && parser.Command() == 'm' {
				cellbuf.ReadStyle(parser.Params(), &pen)
			}
			rest, state = rest[n:], next
		}
		rows[i] = carried + row
	}
	return rows
}
