package data

// Local tickets (fork addition): the tickets that already have local work (our `task` tool: a task per issue or
// work item), read once per run from config.ticketsCommand, so the Issues and Boards rows can mark them. The
// command prints one ticket per line: "owner/repo#12" for an issue, "AB#9209" for a work item.

import (
	"bufio"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

var localTickets struct {
	sync.RWMutex
	set   map[string]bool
	ready chan struct{}
}

// LoadLocalTickets runs the command in the background (sh -c, 5 s at most); an empty command does nothing.
func LoadLocalTickets(command string) {
	localTickets.Lock()
	localTickets.set = nil
	localTickets.ready = make(chan struct{})
	ready := localTickets.ready
	localTickets.Unlock()
	if strings.TrimSpace(command) == "" {
		close(ready)
		return
	}
	go func() {
		defer close(ready)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "sh", "-c", command).Output()
		if err != nil {
			return
		}
		set := map[string]bool{}
		sc := bufio.NewScanner(strings.NewReader(string(out)))
		for sc.Scan() {
			if t := strings.TrimSpace(sc.Text()); t != "" {
				set[strings.ToLower(t)] = true
			}
		}
		localTickets.Lock()
		localTickets.set = set
		localTickets.Unlock()
	}()
}

// WaitLocalTickets waits for the load (at most d), so rows built right after it can be marked.
func WaitLocalTickets(d time.Duration) {
	localTickets.RLock()
	ready := localTickets.ready
	localTickets.RUnlock()
	if ready == nil {
		return
	}
	select {
	case <-ready:
	case <-time.After(d):
	}
}

// HasLocalTicket: "owner/repo#12" or "AB#9209" (case-insensitive).
func HasLocalTicket(ticket string) bool {
	localTickets.RLock()
	defer localTickets.RUnlock()
	return localTickets.set[strings.ToLower(ticket)]
}

// IssueTicket and WorkItemTicket are the keys of the two kinds.
func IssueTicket(repoNameWithOwner string, number int) string {
	return repoNameWithOwner + "#" + strconv.Itoa(number)
}

func WorkItemTicket(id int) string { return "AB#" + strconv.Itoa(id) }
