package ticket

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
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

// Update reads the Ticket file for rawID and applies ops.
// The lock covers the read and the replace. The index is left alone.
func Update(home, rawID string, ops []Op) (tkt Ticket, err error) {
	if err := validateOps(ops); err != nil {
		return Ticket{}, err
	}
	repo, seq, err := ParseID(rawID)
	if err != nil {
		return Ticket{}, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid ticket id %q", rawID))
	}
	canonical := CanonicalID(repo, seq)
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

	rel := path.Join("issues", repo, canonical+".md")
	abs := filepath.Join(home, "issues", repo, canonical+".md")
	data, err := os.ReadFile(abs)
	if errors.Is(err, os.ErrNotExist) {
		return Ticket{}, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", canonical))
	}
	if err != nil {
		return Ticket{}, err
	}
	tkt, err = Read(rel, data)
	if err != nil {
		return Ticket{}, err
	}
	next := tkt
	for _, op := range ops {
		switch op.Kind {
		case "title":
			next.Title = op.Value
		case "status":
			next.Status = op.Value
		case "priority":
			next.Priority = op.Value
		case "add-tag":
			next.Tags = addTag(next.Tags, op.Value)
		case "remove-tag":
			next.Tags = removeTag(next.Tags, op.Value)
		case "branch":
			next.Branch = op.Value
		case "external-id":
			next.ExternalID = op.Value
		case "external-url":
			next.ExternalURL = op.Value
		case "append":
			next.Body = joinAppend(next.Body, op.Value)
		default:
			return Ticket{}, fmt.Errorf("pk update: unhandled flag %s", op.Kind)
		}
	}
	if unchanged(tkt, next) {
		return tkt, nil
	}
	bodyChanged := next.Body != tkt.Body
	next.UpdatedAt = time.Now().Truncate(time.Second).Format("2006-01-02T15:04:05-07:00")
	var out []byte
	if bodyChanged {
		out, err = render(next, []byte(next.Body))
	} else {
		out, err = renderKeepingBody(next, data)
	}
	if err != nil {
		return Ticket{}, err
	}
	if err = registry.WriteAtomic(abs, out); err != nil {
		return Ticket{}, err
	}
	return next, nil
}

func validateOps(ops []Op) error {
	for _, op := range ops {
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

// renderKeepingBody replaces frontmatter and keeps the bytes after the closing
// frontmatter separator. A frontmatter-only update must not rewrap the body.
func renderKeepingBody(tkt Ticket, original []byte) ([]byte, error) {
	raw, err := marshalFront(tkt)
	if err != nil {
		return nil, err
	}
	suffix, err := bodySuffix(original)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(raw)+len(suffix)+8)
	out = append(out, "---\n"...)
	out = append(out, raw...)
	out = append(out, "---\n"...)
	out = append(out, suffix...)
	return out, nil
}

func bodySuffix(original []byte) (string, error) {
	rest, ok := strings.CutPrefix(string(original), "---\n")
	if !ok {
		return "", errors.New("missing frontmatter")
	}
	_, suffix, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return "", errors.New("missing closing frontmatter")
	}
	return suffix, nil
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
