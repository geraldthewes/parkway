package ticket

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
)

// Op is one pk update flag in left-to-right order.
// Kind is the flag name without the leading dashes.
type Op struct {
	Kind  string
	Value string
}

// Update appends one update op for rawID and projects the file and the index.
// The op applies to the log. A hand-edited file is ignored.
// project runs inside the lock. An unchanged Ticket appends nothing and leaves
// the file alone, and still runs project. A failed projection returns the
// Ticket so the caller can name its id.
func Update(home, rawID string, ops []Op, project func(string) error) (tkt Ticket, err error) {
	if err := validateOps(ops); err != nil {
		return Ticket{}, err
	}
	repo, _, _, err := ParseID(rawID)
	if err != nil {
		return Ticket{}, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid ticket id %q", rawID))
	}
	canonical := rawID
	repos, err := registry.Load(home)
	if err != nil {
		return Ticket{}, err
	}
	if !repoKnown(repos, repo) {
		return Ticket{}, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", canonical))
	}

	unlock, err := registry.Lock(home)
	if err != nil {
		return Ticket{}, err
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

	data, _, err := ReadLog(home)
	if err != nil {
		return Ticket{}, err
	}
	tickets, err := ReplayLog(data)
	if err != nil {
		return Ticket{}, err
	}
	found := false
	for _, item := range tickets {
		if item.ID == canonical {
			tkt = item
			found = true
			break
		}
	}
	if !found {
		return Ticket{}, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", canonical))
	}
	next := tkt
	for _, op := range ops {
		if err := applyField(&next, fieldName(op.Kind), op.Value); err != nil {
			return Ticket{}, err
		}
	}
	if unchanged(tkt, next) {
		if project != nil {
			if err = project(home); err != nil {
				return tkt, err
			}
		}
		return tkt, nil
	}
	next.UpdatedAt = time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	if err = appendUpdate(home, next, ops); err != nil {
		return Ticket{}, err
	}
	if err = WriteProjected(home, next); err != nil {
		return next, err
	}
	if project != nil {
		if err = project(home); err != nil {
			return next, err
		}
	}
	return next, nil
}

func validateOps(ops []Op) error {
	for i := range ops {
		op := &ops[i]
		switch op.Kind {
		case "title":
			if strings.ContainsAny(op.Value, "\r\n") {
				return pkerr.New(pkerr.Invalid, "title contains a newline")
			}
			if op.Value == "" {
				return pkerr.New(pkerr.Invalid, "title is empty")
			}
		case "status":
			if !ValidStatus(op.Value) {
				return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid status %q", op.Value))
			}
		case "priority":
			if op.Value != "" && !ValidPriority(op.Value) {
				return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid priority %q", op.Value))
			}
		case "type":
			if op.Value == "" {
				break
			}
			canon, ok := CanonicalType(op.Value)
			if !ok {
				return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid type %q", op.Value))
			}
			op.Value = canon
		case "add-tag", "remove-tag":
			if op.Value == "" || strings.ContainsAny(op.Value, "\r\n") {
				return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid tag %q", op.Value))
			}
		case "branch":
			if strings.ContainsAny(op.Value, "\r\n") {
				return pkerr.New(pkerr.Invalid, "branch contains a newline")
			}
		case "external-id", "external-url":
			// Opaque strings. An empty value clears the field. There is no format check.
		case "append":
			if op.Value == "" {
				return pkerr.New(pkerr.Invalid, "append is empty")
			}
		default:
			return fmt.Errorf("pk update: unhandled flag %s", op.Kind)
		}
	}
	return nil
}

func addTag(tags []string, tag string) []string {
	for _, existing := range tags {
		if existing == tag {
			return tags
		}
	}
	out := make([]string, len(tags)+1)
	copy(out, tags)
	out[len(tags)] = tag
	return out
}

func removeTag(tags []string, tag string) []string {
	out := make([]string, 0, len(tags))
	for _, existing := range tags {
		if existing != tag {
			out = append(out, existing)
		}
	}
	return out
}

func joinAppend(body, chunk string) string {
	trimmed := strings.TrimRightFunc(body, unicode.IsSpace)
	if trimmed == "" {
		return chunk
	}
	return trimmed + "\n\n" + chunk
}

func unchanged(before, after Ticket) bool {
	return before.Title == after.Title &&
		before.Status == after.Status &&
		before.Priority == after.Priority &&
		before.Type == after.Type &&
		before.Branch == after.Branch &&
		before.ExternalID == after.ExternalID &&
		before.ExternalURL == after.ExternalURL &&
		before.Body == after.Body &&
		sameTags(before.Tags, after.Tags)
}

func sameTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func repoKnown(repos []registry.Repo, id string) bool {
	for _, repo := range repos {
		if repo.ID == id {
			return true
		}
	}
	return false
}
