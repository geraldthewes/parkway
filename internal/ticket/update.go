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
// A new Tag spelling is invalid: Update does not create Tags.
func Update(home, rawID string, ops []Op, project func(string) error) (Ticket, error) {
	return UpdateAllowing(home, rawID, ops, nil, project)
}

// TagIndex is a cache of Repo tags and Ticket ids.
// Signature is the ops.jsonl size and mtime the cache was built from.
// The bool is false when the cache has not stored a signature.
type TagIndex interface {
	Signature() (LogSig, bool, error)
	RepoTags(repo string) ([]string, error)
	HasTicket(id string) (bool, error)
}

// MissingTags reports distinct --add-tag spellings the Repo does not have,
// in flag order. It validates ops and the Ticket before reporting any.
// When idx has the same ops.jsonl signature StatLog reports, the Repo's tags
// come from that cache. A nil idx, a missing signature, or a different
// signature folds the log. The caller still folds under its lock before appending.
func MissingTags(home, rawID string, ops []Op, idx TagIndex) ([]string, error) {
	if err := validateOps(ops); err != nil {
		return nil, err
	}
	repo, _, _, err := ParseID(rawID)
	if err != nil {
		return nil, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid ticket id %q", rawID))
	}
	repos, err := registry.Load(home)
	if err != nil {
		return nil, err
	}
	if !repoKnown(repos, repo) {
		return nil, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", rawID))
	}
	if idx != nil {
		tags, fresh, err := tagsFromIndex(home, rawID, repo, idx)
		if err != nil {
			return nil, err
		}
		if fresh {
			return missingTagSpellings(tags, ops), nil
		}
	}
	tickets, tags, err := readFold(home, repos)
	if err != nil {
		return nil, err
	}
	if !ticketFound(tickets, rawID) {
		return nil, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", rawID))
	}
	return missingTagSpellings(tags[repo], ops), nil
}

// tagsFromIndex reports the Repo's tags when the cache signature matches the log.
// fresh is false when the cache cannot answer, and the caller folds instead.
func tagsFromIndex(home, id, repo string, idx TagIndex) ([]string, bool, error) {
	sig, err := StatLog(home)
	if err != nil {
		return nil, false, err
	}
	stored, ok, err := idx.Signature()
	if err != nil {
		return nil, false, err
	}
	if !ok || stored != sig {
		return nil, false, nil
	}
	has, err := idx.HasTicket(id)
	if err != nil {
		return nil, false, err
	}
	if !has {
		return nil, false, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", id))
	}
	tags, err := idx.RepoTags(repo)
	if err != nil {
		return nil, false, err
	}
	return tags, true, nil
}

// UpdateAllowing appends tag_create for each distinct new spelling in allow,
// then one Ticket update when the Ticket changed.
// allow is the set of spellings the caller has confirmed. A new spelling
// outside allow is invalid and appends nothing.
// updated_at moves only when a Ticket op is appended.
func UpdateAllowing(home, rawID string, ops []Op, allow []string, project func(string) error) (tkt Ticket, err error) {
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

	tickets, tags, err := readFold(home, repos)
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
	allowed := make(map[string]struct{}, len(allow))
	for _, tag := range allow {
		allowed[tag] = struct{}{}
	}
	var creates []string
	for _, tag := range missingTagSpellings(tags[repo], ops) {
		if _, ok := allowed[tag]; !ok {
			return Ticket{}, pkerr.New(pkerr.Invalid, fmt.Sprintf("tag %q is not on repo %q", tag, repo))
		}
		creates = append(creates, tag)
	}
	for _, tag := range creates {
		if err = appendTag(home, repo, "tag_create", tag); err != nil {
			if project != nil {
				_ = project(home)
			}
			return Ticket{}, err
		}
	}
	next := tkt
	for _, op := range ops {
		if err = applyField(&next, fieldName(op.Kind), op.Value); err != nil {
			if len(creates) > 0 && project != nil {
				_ = project(home)
			}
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
		if len(creates) > 0 && project != nil {
			_ = project(home)
		}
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

func ticketFound(tickets []Ticket, id string) bool {
	for _, item := range tickets {
		if item.ID == id {
			return true
		}
	}
	return false
}

func missingTagSpellings(repoTags []string, ops []Op) []string {
	have := make(map[string]struct{}, len(repoTags))
	for _, tag := range repoTags {
		have[tag] = struct{}{}
	}
	var out []string
	seen := make(map[string]struct{})
	for _, op := range ops {
		if op.Kind != "add-tag" {
			continue
		}
		if _, ok := seen[op.Value]; ok {
			continue
		}
		seen[op.Value] = struct{}{}
		if _, ok := have[op.Value]; ok {
			continue
		}
		out = append(out, op.Value)
	}
	return out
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
