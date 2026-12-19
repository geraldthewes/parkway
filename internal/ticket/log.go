package ticket

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
)

// LogSig is the size and mtime of ops.jsonl.
// A missing log is the zero value. Readers treat a matching signature as a fresh index.
type LogSig struct {
	Size  int64
	Mtime int64
}

type logChange struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// logOp is one JSON line. Create sets Title, Body, and Status.
// Update sets Changes and leaves those three nil.
type logOp struct {
	V       int         `json:"v"`
	OpID    string      `json:"op_id"`
	At      string      `json:"at"`
	Actor   string      `json:"actor"`
	Repo    string      `json:"repo"`
	ID      string      `json:"id,omitempty"`
	Kind    string      `json:"op"`
	Tag     string      `json:"tag,omitempty"`
	Title   *string     `json:"title,omitempty"`
	Body    *string     `json:"body,omitempty"`
	Status  *string     `json:"status,omitempty"`
	Changes []logChange `json:"changes,omitempty"`
}

// StatLog reports the size and mtime of ops.jsonl without reading it.
// A missing log is the zero LogSig, the same value ReadLog returns.
// Callers that already stored this signature can skip ReadLog.
func StatLog(home string) (LogSig, error) {
	info, err := os.Stat(filepath.Join(home, "ops.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return LogSig{}, nil
	}
	if err != nil {
		return LogSig{}, err
	}
	return sigFrom(info), nil
}

func sigFrom(info os.FileInfo) LogSig {
	return LogSig{Size: info.Size(), Mtime: info.ModTime().UnixNano()}
}

// ReadLog reads ops.jsonl. A missing file is an empty log.
// The returned bytes are the file that matched sig, including a trailing partial line.
func ReadLog(home string) ([]byte, LogSig, error) {
	logPath := filepath.Join(home, "ops.jsonl")
	for range 8 {
		data, err := os.ReadFile(logPath)
		if errors.Is(err, os.ErrNotExist) {
			return nil, LogSig{}, nil
		}
		if err != nil {
			return nil, LogSig{}, err
		}
		info, err := os.Stat(logPath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, LogSig{}, err
		}
		if info.Size() == int64(len(data)) {
			return data, sigFrom(info), nil
		}
	}
	return nil, LogSig{}, errors.New("ops.jsonl changed while reading")
}

// ReplayLog folds complete ops into Tickets.
// A trailing partial line, one with no newline, is ignored.
// Tag ops are folded and do not create Tickets. ReplayLog does not
// check that a Tag op's Repo is registered.
func ReplayLog(data []byte) ([]Ticket, error) {
	tickets, _, err := Fold(data, nil)
	return tickets, err
}

// Fold replays complete ops into Tickets and each Repo's current Tags.
// registered is the set of Repo ids. Nil skips the unregistered-Repo check.
// An empty set rejects every Tag op. Tag slices are in byte order.
// A Repo with no current Tag is omitted.
func Fold(data []byte, registered map[string]struct{}) ([]Ticket, map[string][]string, error) {
	data = completePrefix(data)
	if len(data) == 0 {
		return nil, nil, nil
	}
	lines := bytes.Split(data, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	out := make([]Ticket, 0)
	index := make(map[string]int, len(lines))
	presence := make(map[string]map[string]bool)
	for i, line := range lines {
		if len(line) == 0 {
			return nil, nil, logParse(i+1, "empty line")
		}
		op, err := decodeOp(line)
		if err != nil {
			return nil, nil, logParse(i+1, err.Error())
		}
		if err := applyOp(&out, index, presence, registered, op); err != nil {
			return nil, nil, logParse(i+1, err.Error())
		}
	}
	return out, currentTags(presence), nil
}

func currentTags(presence map[string]map[string]bool) map[string][]string {
	out := make(map[string][]string)
	for repo, set := range presence {
		names := make([]string, 0, len(set))
		for tag, on := range set {
			if on {
				names = append(names, tag)
			}
		}
		if len(names) == 0 {
			continue
		}
		sort.Strings(names)
		out[repo] = names
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// WriteProjected renders tkt to issues/<repo>/<id>.md.
func WriteProjected(home string, tkt Ticket) error {
	data, err := render(tkt, []byte(tkt.Body))
	if err != nil {
		return err
	}
	dir := filepath.Join(home, "issues")
	repoDir := filepath.Join(dir, tkt.Repo)
	if err := mkdir0700(dir); err != nil {
		return err
	}
	if err := mkdir0700(repoDir); err != nil {
		return err
	}
	return registry.WriteAtomic(filepath.Join(repoDir, tkt.ID+".md"), data)
}

func completePrefix(data []byte) []byte {
	if len(data) == 0 || data[len(data)-1] == '\n' {
		return data
	}
	i := bytes.LastIndexByte(data, '\n')
	if i < 0 {
		return nil
	}
	return data[:i+1]
}

func logParse(line int, msg string) error {
	return pkerr.New(pkerr.Parse, fmt.Sprintf("ops.jsonl:%d: %s", line, msg))
}

func decodeOp(line []byte) (logOp, error) {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	var op logOp
	if err := dec.Decode(&op); err != nil {
		return logOp{}, err
	}
	if dec.More() {
		return logOp{}, errors.New("extra value")
	}
	if op.V != 1 {
		return logOp{}, fmt.Errorf("op version %d", op.V)
	}
	if _, err := ulid.Parse(op.OpID); err != nil {
		return logOp{}, fmt.Errorf("op_id: %w", err)
	}
	if _, err := ulid.Parse(op.Actor); err != nil {
		return logOp{}, fmt.Errorf("actor: %w", err)
	}
	if !stampPattern.MatchString(op.At) {
		return logOp{}, fmt.Errorf("time %q", op.At)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(line, &raw); err != nil {
		return logOp{}, err
	}
	_, hasID := raw["id"]
	_, hasTag := raw["tag"]
	switch op.Kind {
	case "tag_create", "tag_delete":
		if hasID {
			return logOp{}, errors.New("tag op includes id")
		}
		if !hasTag {
			return logOp{}, errors.New("tag op missing tag")
		}
		if op.Tag == "" || strings.ContainsAny(op.Tag, "\r\n") {
			return logOp{}, fmt.Errorf("invalid tag %q", op.Tag)
		}
		if !validRepoID(op.Repo) {
			return logOp{}, fmt.Errorf("repo %q", op.Repo)
		}
		for _, key := range []string{"title", "body", "status", "changes"} {
			if _, ok := raw[key]; ok {
				return logOp{}, errors.New("tag op fields")
			}
		}
		return op, nil
	case "create", "update":
		if hasTag {
			return logOp{}, errors.New("ticket op includes tag")
		}
		if !hasID {
			return logOp{}, fmt.Errorf("id %q", op.ID)
		}
		repo, _, _, err := ParseID(op.ID)
		if err != nil || repo != op.Repo {
			return logOp{}, fmt.Errorf("id %q", op.ID)
		}
		return op, nil
	default:
		return op, nil
	}
}

func applyOp(out *[]Ticket, index map[string]int, presence map[string]map[string]bool, registered map[string]struct{}, op logOp) error {
	switch op.Kind {
	case "create":
		if _, ok := index[op.ID]; ok {
			return fmt.Errorf("duplicate create %s", op.ID)
		}
		if op.Title == nil || op.Body == nil || op.Status == nil || len(op.Changes) != 0 {
			return errors.New("create fields")
		}
		if *op.Title == "" || strings.ContainsAny(*op.Title, "\r\n") {
			return errors.New("invalid title")
		}
		if !ValidStatus(*op.Status) {
			return fmt.Errorf("invalid status %q", *op.Status)
		}
		*out = append(*out, Ticket{
			ID:        op.ID,
			Repo:      op.Repo,
			Title:     *op.Title,
			Status:    *op.Status,
			CreatedAt: op.At,
			UpdatedAt: op.At,
			Body:      *op.Body,
			Path:      path.Join("issues", op.Repo, op.ID+".md"),
		})
		index[op.ID] = len(*out) - 1
		return nil
	case "update":
		pos, ok := index[op.ID]
		if !ok {
			return fmt.Errorf("unknown ticket %s", op.ID)
		}
		if op.Title != nil || op.Body != nil || op.Status != nil || len(op.Changes) == 0 {
			return errors.New("update fields")
		}
		if (*out)[pos].Repo != op.Repo {
			return fmt.Errorf("repo %q", op.Repo)
		}
		tkt := (*out)[pos]
		for _, change := range op.Changes {
			if err := applyField(&tkt, change.Field, change.Value); err != nil {
				return err
			}
		}
		tkt.UpdatedAt = op.At
		(*out)[pos] = tkt
		return nil
	case "tag_create", "tag_delete":
		if registered != nil {
			if _, ok := registered[op.Repo]; !ok {
				return fmt.Errorf("repo %q is not registered", op.Repo)
			}
		}
		set := presence[op.Repo]
		if set == nil {
			set = make(map[string]bool)
			presence[op.Repo] = set
		}
		set[op.Tag] = op.Kind == "tag_create"
		return nil
	default:
		return fmt.Errorf("op %q", op.Kind)
	}
}

func applyField(tkt *Ticket, field, value string) error {
	switch field {
	case "title":
		if value == "" || strings.ContainsAny(value, "\r\n") {
			return errors.New("invalid title")
		}
		tkt.Title = value
	case "status":
		if !ValidStatus(value) {
			return fmt.Errorf("invalid status %q", value)
		}
		tkt.Status = value
	case "priority":
		if value != "" && !ValidPriority(value) {
			return fmt.Errorf("invalid priority %q", value)
		}
		tkt.Priority = value
	case "type":
		if value == "" {
			tkt.Type = ""
			break
		}
		canon, ok := CanonicalType(value)
		if !ok {
			return fmt.Errorf("invalid type %q", value)
		}
		tkt.Type = canon
	case "add_tag":
		if value == "" || strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("invalid tag %q", value)
		}
		tkt.Tags = addTag(tkt.Tags, value)
	case "remove_tag":
		if value == "" || strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("invalid tag %q", value)
		}
		tkt.Tags = removeTag(tkt.Tags, value)
	case "branch":
		if strings.ContainsAny(value, "\r\n") {
			return errors.New("branch contains a newline")
		}
		tkt.Branch = value
	case "external_id":
		tkt.ExternalID = value
	case "external_url":
		tkt.ExternalURL = value
	case "append":
		if value == "" {
			return errors.New("append is empty")
		}
		tkt.Body = joinAppend(tkt.Body, value)
	default:
		return fmt.Errorf("field %q", field)
	}
	return nil
}

func fieldName(kind string) string {
	switch kind {
	case "add-tag":
		return "add_tag"
	case "remove-tag":
		return "remove_tag"
	case "external-id":
		return "external_id"
	case "external-url":
		return "external_url"
	default:
		return kind
	}
}

func loggedIDs(home string) (map[string]struct{}, error) {
	data, _, err := ReadLog(home)
	if err != nil {
		return nil, err
	}
	registered, err := RegisteredRepos(home)
	if err != nil {
		return nil, err
	}
	tickets, _, err := Fold(data, registered)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{}, len(tickets))
	for _, tkt := range tickets {
		out[tkt.ID] = struct{}{}
	}
	return out, nil
}

func pathMissing(name string) (bool, error) {
	_, err := os.Stat(name)
	if err == nil {
		return false, nil
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return true, nil
	}
	return false, err
}

func ensureActor(home string) (string, error) {
	actorPath := filepath.Join(home, "actor")
	data, err := os.ReadFile(actorPath)
	if err == nil {
		id := string(bytes.TrimSpace(data))
		if _, err := ulid.Parse(id); err != nil {
			return "", pkerr.New(pkerr.Parse, "actor: invalid id")
		}
		return id, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	id, err := newULID()
	if err != nil {
		return "", err
	}
	if err := writeSynced(actorPath, []byte(id+"\n")); err != nil {
		return "", err
	}
	return id, nil
}

func newULID() (string, error) {
	id, err := ulid.New(ulid.Timestamp(time.Now()), rand.Reader)
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

func appendOp(home string, op logOp) error {
	raw, err := json.Marshal(op)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	f, err := os.OpenFile(filepath.Join(home, "ops.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		return closeAppend(f, err)
	}
	if _, err := f.Write(raw); err != nil {
		return closeAppend(f, err)
	}
	if err := f.Sync(); err != nil {
		return closeAppend(f, err)
	}
	return f.Close()
}

func closeAppend(f *os.File, err error) error {
	if cerr := f.Close(); cerr != nil {
		return fmt.Errorf("%w (also closing: %v)", err, cerr)
	}
	return err
}

func writeSynced(name string, data []byte) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		return closeAppend(f, err)
	}
	if _, err := f.Write(data); err != nil {
		return closeAppend(f, err)
	}
	if err := f.Sync(); err != nil {
		return closeAppend(f, err)
	}
	return f.Close()
}

func appendCreate(home string, tkt Ticket) error {
	actor, err := ensureActor(home)
	if err != nil {
		return err
	}
	opID, err := newULID()
	if err != nil {
		return err
	}
	title, body, status := tkt.Title, tkt.Body, tkt.Status
	return appendOp(home, logOp{
		V:      1,
		OpID:   opID,
		At:     tkt.CreatedAt,
		Actor:  actor,
		Repo:   tkt.Repo,
		ID:     tkt.ID,
		Kind:   "create",
		Title:  &title,
		Body:   &body,
		Status: &status,
	})
}

func appendUpdate(home string, tkt Ticket, ops []Op) error {
	actor, err := ensureActor(home)
	if err != nil {
		return err
	}
	opID, err := newULID()
	if err != nil {
		return err
	}
	changes := make([]logChange, len(ops))
	for i, op := range ops {
		changes[i] = logChange{Field: fieldName(op.Kind), Value: op.Value}
	}
	return appendOp(home, logOp{
		V:       1,
		OpID:    opID,
		At:      tkt.UpdatedAt,
		Actor:   actor,
		Repo:    tkt.Repo,
		ID:      tkt.ID,
		Kind:    "update",
		Changes: changes,
	})
}

func appendTag(home, repo, kind, tag string) error {
	actor, err := ensureActor(home)
	if err != nil {
		return err
	}
	opID, err := newULID()
	if err != nil {
		return err
	}
	return appendOp(home, logOp{
		V:     1,
		OpID:  opID,
		At:    time.Now().UTC().Truncate(time.Second).Format(time.RFC3339),
		Actor: actor,
		Repo:  repo,
		Kind:  kind,
		Tag:   tag,
	})
}
