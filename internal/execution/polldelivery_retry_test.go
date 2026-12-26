package execution

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/YoanWai/agent-manager/internal/status"
	"github.com/YoanWai/agent-manager/internal/testenv"
	"github.com/YoanWai/agent-manager/internal/tmux"
)

// The pane can receive the text even when the paste acknowledgement
// or the first read after Enter never reaches the driver.
func TestInboxDoesNotAdviseResendingAnUnconfirmedPaste(t *testing.T) {
	testenv.SkipPOSIXShell(t)
	t.Run("capture after Enter", func(t *testing.T) {
		// Fail plain captures, including the baseline, so a composer read
		// never gets a chance to confirm the paste.
		checkUnconfirmedPaste(t, "*'capture-pane -p -t '*) exit 1")
	})
	t.Run("paste timeout", func(t *testing.T) {
		budget := automaticDeliveryTimeout
		automaticDeliveryTimeout = 2 * time.Second
		t.Cleanup(func() { automaticDeliveryTimeout = budget })
		checkUnconfirmedPaste(t, "*paste-buffer*) \"$real\" \"$@\" || exit 1; exec sleep 10")
	})
}

func checkUnconfirmedPaste(t *testing.T, fault string) {
	t.Helper()
	m := buildModel(t)
	tool := m.cfg.Tools["collapsing-tool"]
	tool.Command = `sh -c 'printf "❯ "; while IFS= read -r line; do printf "received: %s\n" "$line"; done'`
	m.cfg.Tools["collapsing-tool"] = tool
	sess := spawnedSession(t, m, "collapsing-tool")
	sender := senderSession(t, m)
	id := sendFrom(t, m, sender, sess.ID, "run tests")
	pane := settledPane(t, m, sess.ID, "❯")

	interceptDelivery(t, m.poller, fault)
	if _, err := m.poller.maybeDeliverInbox(sess, pane, status.Idle, true); err == nil {
		t.Fatal("expected a failed confirmation")
	}
	settledPane(t, m, sess.ID, "received: run tests")
	if state := messageStatus(t, m, sender, id); state.State != "unsubmitted" {
		t.Fatalf("receipt when confirmation failed: %+v", state)
	}
}

func interceptDelivery(t *testing.T, poller *Runner, fault string) {
	t.Helper()
	real, err := exec.LookPath("tmux")
	testenv.Must(t, err)
	dir := t.TempDir()
	script := "#!/bin/sh\nreal=" + tmux.ShellQuote(real) + "\ncase \"$*\" in " + fault + ";; esac\nexec \"$real\" \"$@\"\n"
	testenv.Must(t, os.WriteFile(filepath.Join(dir, "tmux"), []byte(script), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	poller.tmux, err = tmux.NewWithSocket(testSocket)
	testenv.Must(t, err)
}
