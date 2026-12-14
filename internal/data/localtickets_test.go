package data

import (
	"os"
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

	f := t.TempDir() + "/tickets"
	cmd := "cat " + f
	if err := os.WriteFile(f, []byte("AB#1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	LoadLocalTickets(cmd)
	WaitLocalTickets(2 * time.Second)
	if !HasLocalTicket("AB#1") || HasLocalTicket("AB#9209") {
		t.Error("a new command replaces the list")
	}
	_ = os.WriteFile(f, []byte("AB#1\nAB#2\n"), 0o600) // a task created with gh-dash open
	ReloadLocalTickets()
	WaitLocalTickets(2 * time.Second)
	if !HasLocalTicket("AB#2") {
		t.Error("reload: the new task has no mark")
	}
	_ = os.Remove(f) // a failing run keeps the marks
	ReloadLocalTickets()
	WaitLocalTickets(2 * time.Second)
	if !HasLocalTicket("AB#2") {
		t.Error("a failed reload dropped the marks")
	}
	LoadLocalTickets("")
	WaitLocalTickets(time.Millisecond)
}
