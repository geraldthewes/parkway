package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/geraldthewes/parkway/internal/index"
	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
	"github.com/geraldthewes/parkway/internal/ticket"
)

var allStatuses = []string{"open", "in-progress", "completed", "closed"}

func runRepoInfo(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	repoID, err := parseRepoInfo(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	info, err := repoInfo(home, repoID)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if asJSON {
		return writeOK(stdout, stderr, nil, repoInfoData{Repo: info})
	}
	writeRepoInfo(stdout, info)
	return 0
}

func parseRepoInfo(args []string) (string, error) {
	var repo string
	saw := false
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			return "", fmt.Errorf("pk repo info: unknown flag %s", a)
		}
		if saw {
			return "", errors.New("pk repo info: unexpected argument")
		}
		repo = a
		saw = true
	}
	if !saw {
		return "", errors.New("pk repo info: repo is required")
	}
	return repo, nil
}

func repoInfo(home, repoID string) (info repoInfoJSON, err error) {
	if _, err := os.Stat(home); errors.Is(err, os.ErrNotExist) {
		return repoInfoJSON{}, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repoID))
	} else if err != nil {
		return repoInfoJSON{}, err
	}
	repos, err := registry.Load(home)
	if err != nil {
		return repoInfoJSON{}, err
	}
	if _, ok := findRepo(repos, repoID); !ok {
		return repoInfoJSON{}, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repoID))
	}

	unlock, err := registry.Lock(home)
	if err != nil {
		return repoInfoJSON{}, err
	}
	defer func() {
		if uerr := unlock(); uerr != nil {
			if err != nil {
				err = fmt.Errorf("%w (also unlocking: %v)", err, uerr)
				return
			}
			err = uerr
		}
	}()

	repos, err = registry.Load(home)
	if err != nil {
		return repoInfoJSON{}, err
	}
	repo, ok := findRepo(repos, repoID)
	if !ok {
		return repoInfoJSON{}, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repoID))
	}

	store, err := index.Open(home)
	if err != nil {
		return repoInfoJSON{}, err
	}
	defer func() {
		err = closeIndex(store, err)
	}()
	if err = store.SyncRepo(home, repo.ID, ""); err != nil {
		return repoInfoJSON{}, err
	}
	listed, err := store.List(repo.ID, allStatuses, nil, nil, nil)
	if err != nil {
		return repoInfoJSON{}, err
	}
	tickets := make([]ticket.Ticket, 0, len(listed))
	for _, item := range listed {
		tkt, err := store.Ticket(item.ID)
		if err != nil {
			return repoInfoJSON{}, err
		}
		tickets = append(tickets, tkt)
	}
	if err = rejectRepoStray(home, repo.ID, tickets); err != nil {
		return repoInfoJSON{}, err
	}
	for _, tkt := range tickets {
		if err = ticket.WriteProjected(home, tkt); err != nil {
			return repoInfoJSON{}, namedTicket(err, tkt.ID)
		}
	}
	if err = refreshIndexFiles(store, home); err != nil {
		return repoInfoJSON{}, err
	}
	tags, err := store.RepoTags(repo.ID)
	if err != nil {
		return repoInfoJSON{}, err
	}
	if tags == nil {
		tags = []string{}
	}
	absHome, err := filepath.Abs(home)
	if err != nil {
		return repoInfoJSON{}, err
	}
	absHome = filepath.Clean(absHome)
	info = repoInfoJSON{
		ID:         repo.ID,
		GitURL:     repo.GitURL,
		Home:       absHome,
		TicketsDir: filepath.Join(absHome, "issues", repo.ID),
		Tags:       tags,
	}
	for _, item := range listed {
		switch item.Status {
		case "open":
			info.Open++
		case "in-progress":
			info.InProgress++
		case "completed":
			info.Completed++
		case "closed":
			info.Closed++
		}
	}
	return info, nil
}

func refreshIndexFiles(store *index.Store, home string) error {
	data, sig, err := ticket.ReadLog(home)
	if err != nil {
		return err
	}
	registered, err := ticket.RegisteredRepos(home)
	if err != nil {
		return err
	}
	tickets, tags, err := ticket.Fold(data, registered)
	if err != nil {
		return err
	}
	return store.ReplaceFromLog(home, tickets, tags, sig)
}

func rejectRepoStray(home, repo string, tickets []ticket.Ticket) error {
	dir := filepath.Join(home, "issues", repo)
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	relDir := path.Join("issues", repo)
	if !info.IsDir() {
		return pkerr.New(pkerr.Parse, relDir+": not a canonical ticket file")
	}
	produced := make(map[string]struct{}, len(tickets))
	for _, tkt := range tickets {
		produced[tkt.ID] = struct{}{}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, ent := range entries {
		name := ent.Name()
		rel := path.Join(relDir, name)
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		id, ok := strings.CutSuffix(name, ".md")
		if !ok || !canonicalTicketName(repo, name) || !st.Mode().IsRegular() {
			return pkerr.New(pkerr.Parse, rel+": not a canonical ticket file")
		}
		if _, ok := produced[id]; !ok {
			return pkerr.New(pkerr.Parse, rel+": not produced by the op log")
		}
	}
	return nil
}

type repoInfoData struct {
	Repo repoInfoJSON `json:"repo"`
}

type repoInfoJSON struct {
	ID         string   `json:"id"`
	GitURL     string   `json:"git_url"`
	Home       string   `json:"home"`
	TicketsDir string   `json:"tickets_dir"`
	Open       int      `json:"open"`
	InProgress int      `json:"in_progress"`
	Completed  int      `json:"completed"`
	Closed     int      `json:"closed"`
	Tags       []string `json:"tags"`
}

func writeRepoInfo(stdout io.Writer, info repoInfoJSON) {
	fmt.Fprintf(stdout, "id: %s\n", info.ID)
	fmt.Fprintf(stdout, "git_url: %s\n", info.GitURL)
	fmt.Fprintf(stdout, "home: %s\n", info.Home)
	fmt.Fprintf(stdout, "tickets_dir: %s\n", info.TicketsDir)
	fmt.Fprintf(stdout, "open: %d\n", info.Open)
	fmt.Fprintf(stdout, "in_progress: %d\n", info.InProgress)
	fmt.Fprintf(stdout, "completed: %d\n", info.Completed)
	fmt.Fprintf(stdout, "closed: %d\n", info.Closed)
	if len(info.Tags) == 0 {
		fmt.Fprint(stdout, "tags: ~\n")
		return
	}
	fmt.Fprintf(stdout, "tags: %s\n", strings.Join(info.Tags, " "))
}
