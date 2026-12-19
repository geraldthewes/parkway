package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mattn/go-isatty"

	"github.com/geraldthewes/parkway/internal/index"
	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/ticket"
)

func runUpdate(args []string, env []string, stdin io.Reader, stdout, stderr io.Writer, asJSON bool) int {
	id, ops, err := parseUpdate(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	var allow []string
	if hasAddTag(ops) {
		missing, err := missingTags(home, id, ops)
		if err != nil {
			return fail(stdout, stderr, asJSON, err)
		}
		allow, err = confirmNewTags(id, missing, stdin, stderr, asJSON)
		if err != nil {
			return fail(stdout, stderr, asJSON, err)
		}
	}
	tkt, err := ticket.UpdateAllowing(home, id, ops, allow, syncHome)
	if err != nil {
		if tkt.ID != "" {
			return fail(stdout, stderr, asJSON, namedTicket(err, tkt.ID))
		}
		return fail(stdout, stderr, asJSON, err)
	}
	if asJSON {
		return writeOK(stdout, stderr, nil, showJSON(tkt))
	}
	fmt.Fprintf(stdout, "%s\n", tkt.ID)
	return 0
}

// missingTags reads Repo tags from the index when its ops.jsonl signature
// matches. A cache that cannot be opened has no signature to match, so the
// log is folded. UpdateAllowing still folds under the lock before it appends.
func missingTags(home, id string, ops []ticket.Op) ([]string, error) {
	store, openErr := index.Open(home)
	var idx ticket.TagIndex
	if openErr == nil {
		idx = store
	}
	missing, err := ticket.MissingTags(home, id, ops, idx)
	if store != nil {
		return missing, closeIndex(store, err)
	}
	return missing, err
}

func hasAddTag(ops []ticket.Op) bool {
	for _, op := range ops {
		if op.Kind == "add-tag" {
			return true
		}
	}
	return false
}

func confirmNewTags(id string, missing []string, stdin io.Reader, stderr io.Writer, asJSON bool) ([]string, error) {
	if len(missing) == 0 {
		return nil, nil
	}
	repo, _, _, err := ticket.ParseID(id)
	if err != nil {
		return nil, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid ticket id %q", id))
	}
	if asJSON || !stdinIsTerminal(stdin) {
		return nil, pkerr.New(pkerr.Invalid, fmt.Sprintf("tag %q is not on repo %q", missing[0], repo))
	}
	for _, tag := range missing {
		if _, err := fmt.Fprintf(stderr, "Do you want to create new tag %s yes/no\n", tag); err != nil {
			return nil, err
		}
		answer, err := readAnswer(stdin)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(answer, "yes") {
			return nil, pkerr.New(pkerr.Invalid, fmt.Sprintf("tag %q was not confirmed", tag))
		}
	}
	return missing, nil
}

func stdinIsTerminal(stdin io.Reader) bool {
	f, ok := stdin.(*os.File)
	return ok && isatty.IsTerminal(f.Fd())
}

func readAnswer(stdin io.Reader) (string, error) {
	if stdin == nil {
		return "", nil
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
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
		"title", "status", "priority", "type", "add-tag", "remove-tag",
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
