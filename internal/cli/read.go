package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/geraldthewes/parkway/internal/index"
	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
	"github.com/geraldthewes/parkway/internal/ticket"
)

func runList(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	repo, statuses, tags, priorities, types, err := parseList(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	if err := validateListFlags(statuses, tags, priorities, types); err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if len(statuses) == 0 {
		statuses = []string{"open", "in-progress"}
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	repos, err := registry.Load(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if _, ok := findRepo(repos, repo); !ok {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repo)))
	}
	store, err := index.Open(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	var listed []index.Listed
	err = store.SyncRepo(home, repo, "")
	if err == nil {
		listed, err = store.List(repo, statuses, tags, priorities, types)
	}
	err = closeIndex(store, err)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if asJSON {
		return writeOK(stdout, stderr, nil, listData{Tickets: listJSONFrom(listed)})
	}
	writeListed(stdout, listed)
	return 0
}

func writeListed(stdout io.Writer, listed []index.Listed) {
	type row struct {
		id, status, priority, typ, title string
	}
	rows := make([]row, len(listed))
	var idWidth, statusWidth, priorityWidth, typeWidth int
	for i, item := range listed {
		priority := item.Priority
		if priority == "" {
			priority = "-"
		}
		typ := item.Type
		if typ == "" {
			typ = "-"
		}
		rows[i] = row{item.ID, item.Status, priority, typ, item.Title}
		if n := len(item.ID); n > idWidth {
			idWidth = n
		}
		if n := len(item.Status); n > statusWidth {
			statusWidth = n
		}
		if n := len(priority); n > priorityWidth {
			priorityWidth = n
		}
		if n := len(typ); n > typeWidth {
			typeWidth = n
		}
	}
	for _, item := range rows {
		fmt.Fprintf(stdout, "%-*s  %-*s  %-*s  %-*s  %s\n", idWidth, item.id, statusWidth, item.status, priorityWidth, item.priority, typeWidth, item.typ, item.title)
	}
}

func validateListFlags(statuses, tags, priorities, types []string) error {
	for _, status := range statuses {
		if !ticket.ValidStatus(status) {
			return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid status %q", status))
		}
	}
	for _, tag := range tags {
		if tag == "" || strings.ContainsAny(tag, "\r\n") {
			return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid tag %q", tag))
		}
	}
	for _, priority := range priorities {
		if !ticket.ValidPriority(priority) {
			return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid priority %q", priority))
		}
	}
	return canonicalTypes(types)
}

func canonicalTypes(types []string) error {
	for i, typ := range types {
		canon, ok := ticket.CanonicalType(typ)
		if !ok {
			return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid type %q", typ))
		}
		types[i] = canon
	}
	return nil
}

type listData struct {
	Tickets []listJSON `json:"tickets"`
}

type listJSON struct {
	ID         string   `json:"id"`
	Repo       string   `json:"repo"`
	Title      string   `json:"title"`
	Status     string   `json:"status"`
	Priority   *string  `json:"priority"`
	Type       *string  `json:"type"`
	Tags       []string `json:"tags"`
	Branch     *string  `json:"branch"`
	ExternalID *string  `json:"external_id"`
	UpdatedAt  string   `json:"updated_at"`
}

func runRepoList(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	if err := parseRepoList(args); err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if _, err := os.Stat(home); errors.Is(err, os.ErrNotExist) {
		return writeRepoList(stdout, stderr, asJSON, nil)
	} else if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	repos, err := registry.Load(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].ID < repos[j].ID })
	if len(repos) == 0 {
		return writeRepoList(stdout, stderr, asJSON, nil)
	}
	store, err := index.Open(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	var counts map[string]index.StatusCounts
	for _, repo := range repos {
		if err = store.SyncRepo(home, repo.ID, ""); err != nil {
			break
		}
	}
	if err == nil {
		counts, err = store.Counts()
	}
	err = closeIndex(store, err)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	lines := make([]repoListJSON, 0, len(repos))
	for _, repo := range repos {
		c := counts[repo.ID]
		lines = append(lines, repoListJSON{
			ID:         repo.ID,
			GitURL:     repo.GitURL,
			Open:       c.Open,
			InProgress: c.InProgress,
		})
	}
	return writeRepoList(stdout, stderr, asJSON, lines)
}

func parseRepoList(args []string) error {
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			return fmt.Errorf("pk repo list: unknown flag %s", a)
		}
		return errors.New("pk repo list: unexpected argument")
	}
	return nil
}

func writeRepoList(stdout, stderr io.Writer, asJSON bool, repos []repoListJSON) int {
	if repos == nil {
		repos = []repoListJSON{}
	}
	if asJSON {
		return writeOK(stdout, stderr, nil, repoListData{Repos: repos})
	}
	for _, repo := range repos {
		fmt.Fprintf(stdout, "%s\t%s\topen=%d\tin_progress=%d\n", repo.ID, repo.GitURL, repo.Open, repo.InProgress)
	}
	return 0
}

type repoListData struct {
	Repos []repoListJSON `json:"repos"`
}

type repoListJSON struct {
	ID         string `json:"id"`
	GitURL     string `json:"git_url"`
	Open       int    `json:"open"`
	InProgress int    `json:"in_progress"`
}

func listJSONFrom(items []index.Listed) []listJSON {
	out := make([]listJSON, 0, len(items))
	for _, item := range items {
		tags := item.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, listJSON{
			ID:         item.ID,
			Repo:       item.Repo,
			Title:      item.Title,
			Status:     item.Status,
			Priority:   optional(item.Priority),
			Type:       optional(item.Type),
			Tags:       tags,
			Branch:     optional(item.Branch),
			ExternalID: optional(item.ExternalID),
			UpdatedAt:  item.UpdatedAt,
		})
	}
	return out
}

func runShow(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	id, err := parseShow(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	repo, _, _, err := ticket.ParseID(id)
	if err != nil {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid ticket id %q", id)))
	}
	canonical := id
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	repos, err := registry.Load(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if _, ok := findRepo(repos, repo); !ok {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", canonical)))
	}
	store, err := index.Open(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	tkt, raw, err := readShow(store, home, repo, canonical)
	err = closeIndex(store, err)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if asJSON {
		return writeOK(stdout, stderr, nil, ticketData{Ticket: showJSON(tkt)})
	}
	if _, err := stdout.Write(raw); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	return 0
}

func readShow(store *index.Store, home, repo, id string) (ticket.Ticket, []byte, error) {
	if err := store.SyncRepo(home, repo, id); err != nil {
		return ticket.Ticket{}, nil, err
	}
	tkt, err := store.Ticket(id)
	if err != nil {
		return ticket.Ticket{}, nil, err
	}
	if err := ticket.WriteProjected(home, tkt); err != nil {
		return ticket.Ticket{}, nil, err
	}
	raw, err := os.ReadFile(filepath.Join(home, "issues", repo, id+".md"))
	if err != nil {
		return ticket.Ticket{}, nil, err
	}
	return tkt, raw, nil
}

// syncHome replays ops.jsonl into the index when the log signature changed.
func syncHome(home string) error {
	store, err := index.Open(home)
	if err != nil {
		return err
	}
	err = store.SyncRepo(home, "", "")
	return closeIndex(store, err)
}

func closeIndex(store *index.Store, err error) error {
	if cerr := store.Close(); cerr != nil {
		if err != nil {
			return fmt.Errorf("%w (also closing index: %v)", err, cerr)
		}
		return cerr
	}
	return err
}

func parseShow(args []string) (string, error) {
	if len(args) == 0 {
		return "", errors.New("pk show: ticket id is required")
	}
	var id string
	saw := false
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			return "", fmt.Errorf("pk show: unknown flag %s", a)
		}
		if saw {
			return "", errors.New("pk show: unexpected argument")
		}
		id = a
		saw = true
	}
	return id, nil
}

func findRepo(repos []registry.Repo, id string) (registry.Repo, bool) {
	for _, repo := range repos {
		if repo.ID == id {
			return repo, true
		}
	}
	return registry.Repo{}, false
}

func parseList(args []string) (repo string, statuses, tags, priorities, types []string, err error) {
	sawRepo := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--status" || a == "--tag" || a == "--priority" || a == "--type":
			if i+1 >= len(args) {
				return "", nil, nil, nil, nil, fmt.Errorf("pk list: %s requires a value", a)
			}
			i++
			switch a {
			case "--status":
				statuses = append(statuses, args[i])
			case "--tag":
				tags = append(tags, args[i])
			case "--type":
				types = append(types, args[i])
			default:
				priorities = append(priorities, args[i])
			}
		case strings.HasPrefix(a, "--status="):
			statuses = append(statuses, strings.TrimPrefix(a, "--status="))
		case strings.HasPrefix(a, "--tag="):
			tags = append(tags, strings.TrimPrefix(a, "--tag="))
		case strings.HasPrefix(a, "--priority="):
			priorities = append(priorities, strings.TrimPrefix(a, "--priority="))
		case strings.HasPrefix(a, "--type="):
			types = append(types, strings.TrimPrefix(a, "--type="))
		case strings.HasPrefix(a, "--"):
			return "", nil, nil, nil, nil, fmt.Errorf("pk list: unknown flag %s", a)
		default:
			if sawRepo {
				return "", nil, nil, nil, nil, errors.New("pk list: unexpected argument")
			}
			repo = a
			sawRepo = true
		}
	}
	if !sawRepo {
		return "", nil, nil, nil, nil, errors.New("pk list: repo is required; see pk repo list")
	}
	return repo, statuses, tags, priorities, types, nil
}
