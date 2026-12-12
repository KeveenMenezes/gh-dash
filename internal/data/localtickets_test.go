package data

import (
	"testing"
	"time"
)

func TestLocalTickets(t *testing.T) {
	LoadLocalTickets(`printf 'Owner/Repo#12\nAB#9209\n\n'`)
	WaitLocalTickets(2 * time.Second)
	for _, k := range []string{IssueTicket("owner/repo", 12), WorkItemTicket(9209), "ab#9209"} {
		if !HasLocalTicket(k) {
			t.Errorf("%s: want a mark", k)
		}
	}
	if HasLocalTicket(IssueTicket("owner/repo", 1)) || HasLocalTicket(WorkItemTicket(1)) {
		t.Error("unknown tickets are marked")
	}

	LoadLocalTickets("exit 3") // a failing command: no marks, no wait
	WaitLocalTickets(2 * time.Second)
	if HasLocalTicket("AB#9209") {
		t.Error("marks kept after a failed load")
	}
	LoadLocalTickets("")
	WaitLocalTickets(time.Millisecond)
}
