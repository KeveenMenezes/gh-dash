package data

// Azure Boards (fork addition): work items over the Azure DevOps REST API, with the token of `az login`.
// `az boards` costs 1-2 s of Python start-up per call; the REST answers in ~0.3 s. The token is asked of
// `az account get-access-token` once per run (warmed in the background when the Boards view exists) and kept
// only in memory.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	adoResource   = "499b84ac-1321-427f-aa17-267ca6975798" // Azure DevOps, for az account get-access-token
	adoAPIVersion = "7.1"
	adoMaxItems   = 200 // the work items batch endpoint takes at most 200 ids
)

var adoFields = []string{
	"System.Id", "System.WorkItemType", "System.Title", "System.State", "System.AssignedTo",
	"System.CreatedBy", "System.Parent", "System.ChangedDate", "System.CreatedDate", "System.TeamProject",
	"System.Tags", "System.IterationPath", "System.Description", "Microsoft.VSTS.TCM.ReproSteps",
}

type WorkItemData struct {
	Id            int
	Type          string
	State         string
	Title         string
	AssignedTo    string // display name; empty when nobody has it
	AssignedLogin string // unique name (the e-mail)
	CreatedBy     string
	Parent        int
	Project       string
	Tags          string
	IterationPath string
	Description   string // HTML, as Azure keeps it (a bug's repro steps when it has no description)
	ChangedDate   time.Time
	CreatedDate   time.Time
	Url           string
}

func (w *WorkItemData) GetRepoNameWithOwner() string { return w.Project }
func (w *WorkItemData) GetTitle() string             { return w.Title }
func (w *WorkItemData) GetNumber() int               { return w.Id }
func (w *WorkItemData) GetUrl() string               { return w.Url }
func (w *WorkItemData) GetUpdatedAt() time.Time      { return w.ChangedDate }

// AzureBoards is one organization/project. Zero fields come from the `az devops configure` defaults.
type AzureBoards struct {
	Organization string // https://dev.azure.com/<org>
	Project      string
	HTTP         *http.Client
	Token        func() (string, error) // defaults to AzToken
}

func NewAzureBoards(organization, project string) (*AzureBoards, error) {
	if organization == "" || project == "" {
		defOrg, defProject := azDevopsDefaults()
		if organization == "" {
			organization = defOrg
		}
		if project == "" {
			project = defProject
		}
	}
	organization = strings.TrimRight(organization, "/")
	if organization == "" || project == "" {
		return nil, errors.New(
			"Azure Boards: set azure.organization and azure.project (or: az devops configure -d organization=URL project=NAME)")
	}
	return &AzureBoards{Organization: organization, Project: project}, nil
}

// azDevopsDefaults reads organization/project from the azure-devops extension config.
func azDevopsDefaults() (org, project string) {
	dir := os.Getenv("AZURE_CONFIG_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".azure")
	}
	f, err := os.Open(filepath.Join(dir, "azuredevops", "config"))
	if err != nil {
		return "", ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "organization":
			org = strings.TrimSpace(v)
		case "project":
			project = strings.TrimSpace(v)
		}
	}
	return org, project
}

// ── token ────────────────────────────────────────────────────────────────────

var azTok struct {
	sync.Mutex
	value string
	until time.Time
}

// AzToken returns the Azure DevOps token of `az login`, cached until shortly before it expires. Concurrent
// callers wait for the one `az` run.
func AzToken() (string, error) {
	azTok.Lock()
	defer azTok.Unlock()
	if azTok.value != "" && time.Now().Before(azTok.until) {
		return azTok.value, nil
	}
	az, err := exec.LookPath("az")
	if err != nil {
		az = "/opt/homebrew/bin/az"
	}
	out, err := exec.Command(az, "account", "get-access-token", "--resource", adoResource, "-o", "json").Output()
	if err != nil {
		return "", errors.New("Azure Boards: no token from az (run az login in this folder's account)")
	}
	var res struct {
		AccessToken string `json:"accessToken"`
		ExpiresOn   int64  `json:"expires_on"`
	}
	if err := json.Unmarshal(out, &res); err != nil || res.AccessToken == "" {
		return "", errors.New("Azure Boards: could not read the az token")
	}
	until := time.Now().Add(30 * time.Minute)
	if res.ExpiresOn > 0 {
		until = time.Unix(res.ExpiresOn, 0).Add(-5 * time.Minute)
	}
	azTok.value, azTok.until = res.AccessToken, until
	return azTok.value, nil
}

// WarmAzToken starts the token fetch in the background, so the first Boards fetch only pays the REST calls.
func WarmAzToken() { go func() { _, _ = AzToken() }() }

func dropAzToken() {
	azTok.Lock()
	azTok.value = ""
	azTok.Unlock()
}

// ── REST ─────────────────────────────────────────────────────────────────────

func (b *AzureBoards) projectURL(path string, query url.Values) string {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api-version", adoAPIVersion)
	return fmt.Sprintf("%s/%s/_apis/%s?%s", b.Organization, url.PathEscape(b.Project), path, query.Encode())
}

func (b *AzureBoards) do(method, u, contentType string, body []byte, out any) error {
	tokenFn := b.Token
	if tokenFn == nil {
		tokenFn = AzToken
	}
	client := b.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	for attempt := 0; ; attempt++ {
		token, err := tokenFn()
		if err != nil {
			return err
		}
		req, err := http.NewRequest(method, u, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", contentType)
		}
		res, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("Azure Boards: %w", err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return err
		}
		// an expired token (the run outlived it): ask az again, once
		if res.StatusCode == http.StatusUnauthorized && attempt == 0 && b.Token == nil {
			dropAzToken()
			continue
		}
		if res.StatusCode >= 400 {
			var e struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(data, &e)
			return fmt.Errorf("Azure Boards: HTTP %d %s", res.StatusCode, e.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(data, out)
	}
}

// WIQL builds the query of a section: a whole SELECT goes as it is; a condition is scoped to the project.
func WIQL(filters string) string {
	f := strings.TrimSpace(filters)
	if strings.HasPrefix(strings.ToUpper(f), "SELECT ") {
		return f
	}
	where := "[System.TeamProject] = @project"
	if f != "" {
		where += " AND (" + f + ")"
	}
	return "SELECT [System.Id] FROM WorkItems WHERE " + where + " ORDER BY [System.ChangedDate] DESC"
}

// FetchWorkItems runs the query and reads its first `limit` items, in the query's order: two requests.
func (b *AzureBoards) FetchWorkItems(filters string, limit int) ([]WorkItemData, error) {
	if limit <= 0 || limit > adoMaxItems {
		limit = adoMaxItems
	}
	q, _ := json.Marshal(map[string]string{"query": WIQL(filters)})
	var wiql struct {
		WorkItems []struct {
			Id int `json:"id"`
		} `json:"workItems"`
	}
	if err := b.do(http.MethodPost, b.projectURL("wit/wiql", url.Values{"$top": {strconv.Itoa(limit)}}),
		"application/json", q, &wiql); err != nil {
		return nil, err
	}
	if len(wiql.WorkItems) == 0 {
		return []WorkItemData{}, nil
	}
	ids := make([]string, 0, min(limit, len(wiql.WorkItems)))
	pos := map[int]int{}
	for i, w := range wiql.WorkItems {
		if i == limit {
			break
		}
		ids = append(ids, strconv.Itoa(w.Id))
		pos[w.Id] = i
	}
	var batch struct {
		Value []adoWorkItem `json:"value"`
	}
	if err := b.do(http.MethodGet, b.projectURL("wit/workitems", url.Values{
		"ids":         {strings.Join(ids, ",")},
		"fields":      {strings.Join(adoFields, ",")},
		"errorPolicy": {"omit"},
	}), "", nil, &batch); err != nil {
		return nil, err
	}
	items := make([]WorkItemData, len(ids))
	for _, raw := range batch.Value {
		if p, ok := pos[raw.Id]; ok && raw.Id != 0 { // id 0: omitted (deleted, or no access)
			items[p] = b.toWorkItem(raw)
		}
	}
	out := items[:0]
	for _, it := range items {
		if it.Id != 0 {
			out = append(out, it)
		}
	}
	return out, nil
}

// Me is the signed-in user's unique name (what System.AssignedTo takes).
func (b *AzureBoards) Me() (string, error) {
	var res struct {
		AuthenticatedUser struct {
			Properties struct {
				Account struct {
					Value string `json:"$value"`
				} `json:"Account"`
			} `json:"properties"`
		} `json:"authenticatedUser"`
	}
	u := b.Organization + "/_apis/connectionData?api-version=" + adoAPIVersion + "-preview"
	if err := b.do(http.MethodGet, u, "", nil, &res); err != nil {
		return "", err
	}
	if res.AuthenticatedUser.Properties.Account.Value == "" {
		return "", errors.New("Azure Boards: could not tell who is signed in")
	}
	return res.AuthenticatedUser.Properties.Account.Value, nil
}

// AssignToMe sets System.AssignedTo to the signed-in user and returns the updated item.
func (b *AzureBoards) AssignToMe(id int) (WorkItemData, error) {
	me, err := b.Me()
	if err != nil {
		return WorkItemData{}, err
	}
	return b.setField(id, "System.AssignedTo", me)
}

// SetState moves the item to a state of its type (Azure fills the reason in) and returns the updated item.
func (b *AzureBoards) SetState(id int, state string) (WorkItemData, error) {
	return b.setField(id, "System.State", state)
}

func (b *AzureBoards) setField(id int, field, value string) (WorkItemData, error) {
	patch, _ := json.Marshal([]map[string]string{{"op": "add", "path": "/fields/" + field, "value": value}})
	var raw adoWorkItem
	if err := b.do(http.MethodPatch, b.projectURL("wit/workitems/"+strconv.Itoa(id), nil),
		"application/json-patch+json", patch, &raw); err != nil {
		return WorkItemData{}, err
	}
	return b.toWorkItem(raw), nil
}

var typeStates struct {
	sync.Mutex
	byKey map[string][]string
}

// States lists the states of a work item type, in the process's order; one request per type and run.
func (b *AzureBoards) States(workItemType string) ([]string, error) {
	k := b.Organization + "|" + b.Project + "|" + workItemType
	typeStates.Lock()
	cached, ok := typeStates.byKey[k]
	typeStates.Unlock()
	if ok {
		return cached, nil
	}
	var res struct {
		Value []struct {
			Name string `json:"name"`
		} `json:"value"`
	}
	if err := b.do(http.MethodGet, b.projectURL("wit/workitemtypes/"+url.PathEscape(workItemType)+"/states", nil),
		"", nil, &res); err != nil {
		return nil, err
	}
	states := make([]string, 0, len(res.Value))
	for _, v := range res.Value {
		states = append(states, v.Name)
	}
	typeStates.Lock()
	if typeStates.byKey == nil {
		typeStates.byKey = map[string][]string{}
	}
	typeStates.byKey[k] = states
	typeStates.Unlock()
	return states, nil
}

type adoIdentity struct {
	DisplayName string `json:"displayName"`
	UniqueName  string `json:"uniqueName"`
}

type adoWorkItem struct {
	Id     int `json:"id"`
	Fields struct {
		Type          string       `json:"System.WorkItemType"`
		Title         string       `json:"System.Title"`
		State         string       `json:"System.State"`
		AssignedTo    *adoIdentity `json:"System.AssignedTo"`
		CreatedBy     *adoIdentity `json:"System.CreatedBy"`
		Parent        int          `json:"System.Parent"`
		ChangedDate   time.Time    `json:"System.ChangedDate"`
		CreatedDate   time.Time    `json:"System.CreatedDate"`
		Project       string       `json:"System.TeamProject"`
		Tags          string       `json:"System.Tags"`
		IterationPath string       `json:"System.IterationPath"`
		Description   string       `json:"System.Description"`
		ReproSteps    string       `json:"Microsoft.VSTS.TCM.ReproSteps"`
	} `json:"fields"`
}

func (b *AzureBoards) toWorkItem(raw adoWorkItem) WorkItemData {
	f := raw.Fields
	w := WorkItemData{
		Id: raw.Id, Type: f.Type, State: f.State, Title: f.Title, Parent: f.Parent,
		Project: f.Project, Tags: f.Tags, IterationPath: f.IterationPath,
		Description: f.Description, ChangedDate: f.ChangedDate, CreatedDate: f.CreatedDate,
	}
	if w.Description == "" {
		w.Description = f.ReproSteps
	}
	if w.Project == "" {
		w.Project = b.Project
	}
	if f.AssignedTo != nil {
		w.AssignedTo, w.AssignedLogin = f.AssignedTo.DisplayName, f.AssignedTo.UniqueName
	}
	if f.CreatedBy != nil {
		w.CreatedBy = f.CreatedBy.DisplayName
	}
	w.Url = fmt.Sprintf("%s/%s/_workitems/edit/%d", b.Organization, url.PathEscape(w.Project), w.Id)
	return w
}

// ── HTML → text ──────────────────────────────────────────────────────────────

var (
	htmlBreakRegex = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|h[1-6]|tr|pre|blockquote)>`)
	htmlItemRegex  = regexp.MustCompile(`(?i)<li[^>]*>`)
	htmlTagRegex   = regexp.MustCompile(`<[^>]*>`)
	blankRunRegex  = regexp.MustCompile(`\n[ \t]*(\n[ \t]*)+`)
)

// HTMLToText turns a work item's HTML description into plain text that reads well as Markdown.
func HTMLToText(s string) string {
	s = htmlBreakRegex.ReplaceAllString(s, "\n")
	s = htmlItemRegex.ReplaceAllString(s, "\n- ")
	s = htmlTagRegex.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, " ", " ")
	s = blankRunRegex.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}
