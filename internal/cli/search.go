package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/geraldthewes/parkway/internal/index"
	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
	"github.com/geraldthewes/parkway/internal/ticket"
)

func runSearch(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	query, repoID, sawRepo, statuses, types, err := parseSearch(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	tokens := strings.FieldsFunc(query, unicode.IsSpace)
	if len(tokens) == 0 {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Invalid, "query is empty"))
	}
	if len(statuses) == 0 {
		statuses = []string{"open", "in-progress", "completed", "closed"}
	} else {
		for _, status := range statuses {
			if !ticket.ValidStatus(status) {
				return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid status %q", status)))
			}
		}
	}
	if err := canonicalTypes(types); err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	repos, err := registry.Load(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	scope := repos
	if sawRepo {
		repo, ok := findRepo(repos, repoID)
		if !ok {
			return fail(stdout, stderr, asJSON, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repoID)))
		}
		scope = []registry.Repo{repo}
	}
	if len(scope) == 0 {
		return writeSearchResult(stdout, stderr, asJSON, nil)
	}
	store, err := index.Open(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	ids := make([]string, len(scope))
	var listed []index.Listed
	for i, repo := range scope {
		ids[i] = repo.ID
		if err = store.SyncRepo(home, repo.ID, ""); err != nil {
			break
		}
	}
	if err == nil {
		listed, err = store.Search(ids, statuses, tokens, types)
	}
	err = closeIndex(store, err)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	return writeSearchResult(stdout, stderr, asJSON, listed)
}

func writeSearchResult(stdout, stderr io.Writer, asJSON bool, listed []index.Listed) int {
	if asJSON {
		return writeOK(stdout, stderr, nil, listData{Tickets: listJSONFrom(listed)})
	}
	writeListed(stdout, listed)
	return 0
}

func parseSearch(args []string) (query, repo string, sawRepo bool, statuses, types []string, err error) {
	sawQuery := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--repo" || a == "--status" || a == "--type":
			if i+1 >= len(args) {
				return "", "", false, nil, nil, fmt.Errorf("pk search: %s requires a value", a)
			}
			i++
			switch a {
			case "--repo":
				repo = args[i]
				sawRepo = true
			case "--type":
				types = append(types, args[i])
			default:
				statuses = append(statuses, args[i])
			}
		case strings.HasPrefix(a, "--repo="):
			repo = strings.TrimPrefix(a, "--repo=")
			sawRepo = true
		case strings.HasPrefix(a, "--status="):
			statuses = append(statuses, strings.TrimPrefix(a, "--status="))
		case strings.HasPrefix(a, "--type="):
			types = append(types, strings.TrimPrefix(a, "--type="))
		case strings.HasPrefix(a, "--"):
			return "", "", false, nil, nil, fmt.Errorf("pk search: unknown flag %s", a)
		default:
			if sawQuery {
				return "", "", false, nil, nil, errors.New("pk search: unexpected argument")
			}
			query = a
			sawQuery = true
		}
	}
	if !sawQuery {
		return "", "", false, nil, nil, errors.New("pk search: query is required")
	}
	return query, repo, sawRepo, statuses, types, nil
}
