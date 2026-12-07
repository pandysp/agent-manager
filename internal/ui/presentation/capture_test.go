package presentation

import (
	"slices"
	"testing"
)

// tmux writes a pen change once and lets it run on across rows; each row
// starts with the pen the rows above left on, until a reset ends it.
func TestCaptureRowsCarryThePenIntoTheNextRow(t *testing.T) {
	capture := "plain\n" +
		"\x1b[1m\x1b[48;2;83;34;55m block\n" +
		" still block\n" +
		"\x1b[0mafter\n" +
		"\x1b[48;5;52mindexed\x1b[49m\n" +
		"last\n"
	want := []string{
		"plain",
		"\x1b[1m\x1b[48;2;83;34;55m block",
		"\x1b[1;48;2;83;34;55m still block",
		"\x1b[1;48;2;83;34;55m\x1b[0mafter",
		"\x1b[48;5;52mindexed\x1b[49m",
		"last",
	}
	if got := CaptureRows(capture); !slices.Equal(got, want) {
		t.Fatalf("CaptureRows =\n%q\nwant\n%q", got, want)
	}
}
