package data

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWIQL(t *testing.T) {
	got := WIQL("[System.AssignedTo] = @Me")
	want := "SELECT [System.Id] FROM WorkItems WHERE [System.TeamProject] = @project AND ([System.AssignedTo] = @Me) ORDER BY [System.ChangedDate] DESC"
	if got != want {
		t.Fatalf("WIQL condition:\n got %q\nwant %q", got, want)
	}
	if got := WIQL(""); !strings.Contains(got, "WHERE [System.TeamProject] = @project ORDER BY") {
		t.Fatalf("WIQL empty: %q", got)
	}
	full := "select [System.Id] from WorkItems where [System.State] = 'Active'"
	if got := WIQL(full); got != full {
		t.Fatalf("WIQL full query changed: %q", got)
	}
}

func TestHTMLToText(t *testing.T) {
	in := `<div>Steps:</div><ul><li>open&nbsp;the app</li><li>tap &quot;Pay&quot;</li></ul><br><br><br><p>Done</p>`
	want := "Steps:\n\n- open the app\n- tap \"Pay\"\n\nDone"
	if got := HTMLToText(in); got != want {
		t.Fatalf("HTMLToText:\n got %q\nwant %q", got, want)
	}
}

func TestFetchWorkItemsKeepsQueryOrder(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("missing bearer token")
		}
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/_apis/wit/wiql"):
			body, _ := io.ReadAll(r.Body)
			var q map[string]string
			_ = json.Unmarshal(body, &q)
			if !strings.Contains(q["query"], "([System.AssignedTo] = @Me)") {
				t.Errorf("query: %s", q["query"])
			}
			if r.URL.Query().Get("$top") != "2" {
				t.Errorf("$top = %q", r.URL.Query().Get("$top"))
			}
			_, _ = io.WriteString(w, `{"workItems":[{"id":30},{"id":10},{"id":20}]}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/_apis/wit/workitems"):
			if got := r.URL.Query().Get("ids"); got != "30,10" {
				t.Errorf("ids = %q", got)
			}
			// the batch answers in id order, with an omitted (null) item
			_, _ = io.WriteString(w, `{"value":[null,{"id":10,"fields":{"System.WorkItemType":"Bug","System.Title":"B",
				"System.State":"Active","Microsoft.VSTS.TCM.ReproSteps":"<p>repro</p>",
				"System.ChangedDate":"2026-12-01T10:00:00Z"}},
				{"id":30,"fields":{"System.WorkItemType":"Task","System.Title":"A","System.State":"New",
				"System.AssignedTo":{"displayName":"Me","uniqueName":"me@x"},"System.TeamProject":"My Proj",
				"System.ChangedDate":"2026-12-02T10:00:00Z"}}]}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	b := &AzureBoards{Organization: srv.URL + "/org", Project: "My Proj", Token: func() (string, error) { return "tok", nil }}
	items, err := b.FetchWorkItems("[System.AssignedTo] = @Me", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Id != 30 || items[1].Id != 10 {
		t.Fatalf("order: %+v", items)
	}
	if items[0].AssignedTo != "Me" || items[0].Url != srv.URL+"/org/My%20Proj/_workitems/edit/30" {
		t.Fatalf("item 30: %+v", items[0])
	}
	if items[1].Description != "<p>repro</p>" || items[1].Project != "My Proj" {
		t.Fatalf("item 10 (bug, repro steps as description): %+v", items[1])
	}
	if !items[0].ChangedDate.Equal(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("changed date: %v", items[0].ChangedDate)
	}
	if len(calls) != 2 {
		t.Fatalf("want 2 requests, got %v", calls)
	}
}

func TestAssignToMe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_apis/connectionData"):
			_, _ = io.WriteString(w, `{"authenticatedUser":{"properties":{"Account":{"$value":"me@x"}}}}`)
		case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/_apis/wit/workitems/7"):
			if ct := r.Header.Get("Content-Type"); ct != "application/json-patch+json" {
				t.Errorf("content type %q", ct)
			}
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"value":"me@x"`) {
				t.Errorf("patch: %s", body)
			}
			_, _ = io.WriteString(w, `{"id":7,"fields":{"System.Title":"T","System.AssignedTo":{"displayName":"Me","uniqueName":"me@x"}}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	b := &AzureBoards{Organization: srv.URL, Project: "P", Token: func() (string, error) { return "tok", nil }}
	w, err := b.AssignToMe(7)
	if err != nil || w.AssignedTo != "Me" {
		t.Fatalf("assign: %+v %v", w, err)
	}
}

func TestStatesAndSetState(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/P/_apis/wit/workitemtypes/User Story/states"):
			calls++
			_, _ = io.WriteString(w, `{"value":[{"name":"New"},{"name":"Active"},{"name":"Closed"}]}`)
		case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/_apis/wit/workitems/7"):
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"path":"/fields/System.State"`) || !strings.Contains(string(body), `"value":"Active"`) {
				t.Errorf("patch: %s", body)
			}
			_, _ = io.WriteString(w, `{"id":7,"fields":{"System.Title":"T","System.State":"Active"}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	b := &AzureBoards{Organization: srv.URL, Project: "P", Token: func() (string, error) { return "tok", nil }}
	for range 2 {
		st, err := b.States("User Story")
		if err != nil || strings.Join(st, ",") != "New,Active,Closed" {
			t.Fatalf("states: %v %v", st, err)
		}
	}
	if calls != 1 {
		t.Errorf("states fetched %d times, want once per type", calls)
	}
	w, err := b.SetState(7, "Active")
	if err != nil || w.State != "Active" {
		t.Fatalf("set state: %+v %v", w, err)
	}
}

func TestHTTPErrorCarriesMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"message":"TF51005: bad query"}`)
	}))
	defer srv.Close()
	b := &AzureBoards{Organization: srv.URL, Project: "P", Token: func() (string, error) { return "tok", nil }}
	if _, err := b.FetchWorkItems("nonsense", 5); err == nil || !strings.Contains(err.Error(), "TF51005") {
		t.Fatalf("err = %v", err)
	}
}

// Against the real Azure DevOps of `az login`: GH_DASH_BOARDS_LIVE=1 go test -run Live ./internal/data/
func TestLiveFetchWorkItems(t *testing.T) {
	if os.Getenv("GH_DASH_BOARDS_LIVE") == "" {
		t.Skip("set GH_DASH_BOARDS_LIVE=1")
	}
	b, err := NewAzureBoards("", "")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	items, err := b.FetchWorkItems("[System.AssignedTo] = @Me AND [System.State] NOT IN ('Closed', 'Removed', 'Done')", 50)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d items in %v", len(items), time.Since(start))
	for i, it := range items {
		if i < 3 {
			t.Logf("%d %s %s %q %s", it.Id, it.Type, it.State, it.Title, it.AssignedTo)
		}
	}
}
