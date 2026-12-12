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
	files, err := collectTickets(home, repos)
	if err != nil {
		return reindexResult{}, err
	}
	warnings, changed := repairCounters(repos, files)
	if changed {
		if err = registry.Save(home, repos); err != nil {
			return reindexResult{}, err
		}
	}
	store, err := index.Open(home)
	if err != nil {
		return reindexResult{}, err
	}
	err = store.ReplaceAll(files)
	err = closeIndex(store, err)
	if err != nil {
		return reindexResult{}, err
	}
	return reindexResult{tickets: len(files), repos: len(repos), warnings: warnings}, nil
}

func repairCounters(repos []registry.Repo, files []index.Parsed) (warnings []string, changed bool) {
	maxSeq := make(map[string]int)
	for _, file := range files {
		if file.Seq > maxSeq[file.Ticket.Repo] {
			maxSeq[file.Ticket.Repo] = file.Seq
		}
	}
	for i := range repos {
		seq, ok := maxSeq[repos[i].ID]
		if !ok || seq < repos[i].NextID {
			continue
		}
		repos[i].NextID = seq + 1
		changed = true
		warnings = append(warnings, "counter_advanced")
	}
	return warnings, changed
}

func collectTickets(home string, repos []registry.Repo) ([]index.Parsed, error) {
	if err := requireRegisteredIssueDirs(home, repos); err != nil {
		return nil, err
	}
	var files []index.Parsed
	for _, repo := range repos {
		got, err := collectRepo(home, repo.ID)
		if err != nil {
			return nil, err
		}
		files = append(files, got...)
	}
	return files, nil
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

func collectRepo(home, repo string) ([]index.Parsed, error) {
	dir := filepath.Join(home, "issues", repo)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var files []index.Parsed
	for _, ent := range entries {
		name := ent.Name()
		rel := path.Join("issues", repo, name)
		seq, ok := canonicalTicketName(repo, name)
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		if !ok || !info.Mode().IsRegular() {
			return nil, pkerr.New(pkerr.Parse, rel+": not a canonical ticket file")
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		tkt, err := ticket.Read(rel, data)
		if err != nil {
			return nil, err
		}
		files = append(files, index.Parsed{
			Ticket: tkt,
			Seq:    seq,
			Size:   info.Size(),
			Mtime:  info.ModTime().UnixNano(),
		})
	}
	return files, nil
}

func canonicalTicketName(repo, name string) (int, bool) {
	id, ok := strings.CutSuffix(name, ".md")
	if !ok {
		return 0, false
	}
	got, seq, err := ticket.ParseID(id)
	if err != nil || got != repo || ticket.CanonicalID(got, seq) != id {
		return 0, false
	}
	return seq, true
}
