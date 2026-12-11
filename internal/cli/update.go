package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
	"github.com/geraldthewes/parkway/internal/ticket"
)

func runUpdate(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	id, ops, err := parseUpdate(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	repo, seq, err := ticket.ParseID(id)
	if err != nil {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid ticket id %q", id)))
	}
	canonical := ticket.CanonicalID(repo, seq)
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
	if err := syncTicket(home, repo, canonical); err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	tkt, err := ticket.Update(home, id, ops)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if err := syncTicket(home, repo, canonical); err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if asJSON {
		return writeOK(stdout, stderr, nil, showJSON(tkt))
	}
	fmt.Fprintf(stdout, "%s\n", tkt.ID)
	return 0
}

func parseUpdate(args []string) (string, []ticket.Op, error) {
	var id string
	sawID := false
	var ops []ticket.Op
	for i := 0; i < len(args); i++ {
		a := args[i]
		kind, eq, ok := updateFlag(a)
		if !ok {
			if strings.HasPrefix(a, "--") {
				return "", nil, fmt.Errorf("pk update: unknown flag %s", a)
			}
			if sawID {
				return "", nil, errors.New("pk update: unexpected argument")
			}
			id = a
			sawID = true
			continue
		}
		var value string
		if eq {
			value = strings.TrimPrefix(a, "--"+kind+"=")
		} else {
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("pk update: --%s requires a value", kind)
			}
			i++
			value = args[i]
		}
		ops = append(ops, ticket.Op{Kind: kind, Value: value})
	}
	if !sawID {
		return "", nil, errors.New("pk update: ticket id is required")
	}
	if len(ops) == 0 {
		return "", nil, errors.New("pk update: at least one flag is required")
	}
	return id, ops, nil
}

func updateFlag(a string) (kind string, eq bool, ok bool) {
	names := []string{
		"title", "status", "priority", "add-tag", "remove-tag",
		"branch", "external-id", "external-url", "append",
	}
	for _, name := range names {
		switch {
		case a == "--"+name:
			return name, false, true
		case strings.HasPrefix(a, "--"+name+"="):
			return name, true, true
		}
	}
	return "", false, false
}
