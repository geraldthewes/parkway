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

func runReindex(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	if err := parseReindex(args); err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	result, err := reindex(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	for _, warning := range result.warnings {
		fmt.Fprintf(stderr, "warning: %s\n", warning)
	}
	if asJSON {
		return writeOK(stdout, stderr, result.warnings, reindexData{
			Tickets: result.tickets,
			Repos:   result.repos,
		})
	}
	fmt.Fprintf(stdout, "tickets: %d\nrepos: %d\n", result.tickets, result.repos)
	return 0
}

type reindexData struct {
	Tickets int `json:"tickets"`
	Repos   int `json:"repos"`
}

type reindexResult struct {
	tickets  int
	repos    int
	warnings []string
}

func parseReindex(args []string) error {
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			return fmt.Errorf("pk reindex: unknown flag %s", a)
		}
		return errors.New("pk reindex: unexpected argument")
	}
	return nil
}

func reindex(home string) (result reindexResult, err error) {
	unlock, err := registry.Lock(home)
	if err != nil {
		return reindexResult{}, err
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

	repos, err := registry.Load(home)
	if err != nil {
		return reindexResult{}, err
	}
	data, sig, err := ticket.ReadLog(home)
	if err != nil {
		return reindexResult{}, err
	}
	registered, err := ticket.RegisteredRepos(home)
	if err != nil {
		return reindexResult{}, err
	}
	tickets, tags, err := ticket.Fold(data, registered)
	if err != nil {
		return reindexResult{}, err
	}
	if err := rejectStray(home, repos, tickets); err != nil {
		return reindexResult{}, err
	}
	store, err := index.Open(home)
	if err != nil {
		return reindexResult{}, err
	}
	err = store.ReplaceFromLog(home, tickets, tags, sig)
	err = closeIndex(store, err)
	if err != nil {
		return reindexResult{}, err
	}
	for _, tkt := range tickets {
		if err := ticket.WriteProjected(home, tkt); err != nil {
			return reindexResult{}, namedTicket(err, tkt.ID)
		}
	}
	return reindexResult{tickets: len(tickets), repos: len(repos)}, nil
}

func rejectStray(home string, repos []registry.Repo, tickets []ticket.Ticket) error {
	if err := requireRegisteredIssueDirs(home, repos); err != nil {
		return err
	}
	produced := make(map[string]struct{}, len(tickets))
	for _, tkt := range tickets {
		produced[tkt.ID] = struct{}{}
	}
	for _, repo := range repos {
		dir := filepath.Join(home, "issues", repo.ID)
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, ent := range entries {
			name := ent.Name()
			rel := path.Join("issues", repo.ID, name)
			info, err := os.Stat(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			id, ok := strings.CutSuffix(name, ".md")
			if !ok || !canonicalTicketName(repo.ID, name) || !info.Mode().IsRegular() {
				return pkerr.New(pkerr.Parse, rel+": not a canonical ticket file")
			}
			if _, ok := produced[id]; !ok {
				return pkerr.New(pkerr.Parse, rel+": not produced by the op log")
			}
		}
	}
	return nil
}

func requireRegisteredIssueDirs(home string, repos []registry.Repo) error {
	known := make(map[string]struct{}, len(repos))
	for _, repo := range repos {
		known[repo.ID] = struct{}{}
	}
	entries, err := os.ReadDir(filepath.Join(home, "issues"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	names := make([]string, len(entries))
	byName := make(map[string]os.DirEntry, len(entries))
	for i, ent := range entries {
		names[i] = ent.Name()
		byName[ent.Name()] = ent
	}
	sort.Strings(names)
	for _, name := range names {
		ent := byName[name]
		if _, ok := known[name]; ok && ent.IsDir() {
			continue
		}
		return pkerr.New(pkerr.Parse, path.Join("issues", name)+": not a registered repo")
	}
	return nil
}

func canonicalTicketName(repo, name string) bool {
	id, ok := strings.CutSuffix(name, ".md")
	if !ok {
		return false
	}
	got, _, _, err := ticket.ParseID(id)
	return err == nil && got == repo
}
