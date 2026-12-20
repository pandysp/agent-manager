package execution

import (
	"errors"
	"strings"
	"testing"

	"github.com/YoanWai/agent-manager/internal/status"
	"github.com/YoanWai/agent-manager/internal/testenv"
	"github.com/YoanWai/agent-manager/internal/tmux"
)

// A fresh draft may replace the paste between two reads of the composer.
// A second Enter would submit that text on the user's behalf.
func TestInboxDoesNotSubmitTheNextDraft(t *testing.T) {
	testenv.SkipPOSIXShell(t)
	m := buildModel(t)
	tool := m.cfg.Tools["collapsing-tool"]
	tool.Command = `sh -c 'stty raw -echo; printf "\033[?2004h❯ "; p=0; ` +
		`while :; do c=$(dd bs=65536 count=1 2>/dev/null | od -An -v -c | tr -d " \n"); ` +
		`case "$c" in *201~*) p=1; printf "[Pasted text #1 +6 lines]";; ` +
		`"\\r") if [ $p = 1 ]; then p=2; printf "\r\n❯ my new draft"; ` +
		`elif [ $p = 2 ]; then printf " !extra\r\n❯ "; fi;; esac; done'`
	m.cfg.Tools["collapsing-tool"] = tool
	sess := spawnedSession(t, m, "collapsing-tool")
	sender := senderSession(t, m)
	id := sendFrom(t, m, sender, sess.ID, "rebase on main\nthen run the suite")
	pane := settledPane(t, m, sess.ID, "❯")
	_, err := m.poller.maybeDeliverInbox(sess, pane, status.Waiting, true)
	after := settledPane(t, m, sess.ID, "my new draft")
	if strings.Contains(after, "!extra") {
		t.Fatalf("a retry submitted the user's draft:\n%s", after)
	}
	if !errors.Is(err, tmux.ErrUnsubmitted) || !strings.Contains(err.Error(), "pane changed") {
		t.Fatalf("an uncertain submit returned %v", err)
	}
	state := messageStatus(t, m, sender, id)
	if state.State != "unsubmitted" || !strings.Contains(state.Reason, "may already have been sent") {
		t.Fatalf("an uncertain submit reads %+v", state)
	}
	if queued, err := m.store.QueuedCount(sess.ID); err != nil || queued != 0 {
		t.Fatalf("queued after the draft changed = %d, %v", queued, err)
	}
}
