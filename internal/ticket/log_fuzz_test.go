package ticket_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/geraldthewes/parkway/internal/ticket"
)

// FuzzOpLine rejects seeded malformed lines and round-trips a create plus an
// update. Any other line that replays must do so twice the same way.
func FuzzOpLine(f *testing.F) {
	const create = `{"v":1,"op_id":"01ARZ3NDEKTSV4RRFFQ69G5FAV","at":"2026-12-10T12:20:00Z","actor":"00000000000000000000000000","repo":"jobforge","id":"jobforge-k7m2qx4p-retry-storm","op":"create","title":"Retry storm","body":"body\n","status":"open"}`
	const update = `{"v":1,"op_id":"01ARZ3NDEKTSV4RRFFQ69G5FAW","at":"2026-12-10T13:20:00Z","actor":"00000000000000000000000000","repo":"jobforge","id":"jobforge-k7m2qx4p-retry-storm","op":"update","changes":[{"field":"title","value":"Later"}]}`
	badV := strings.Replace(create, `"v":1`, `"v":2`, 1)
	badKind := strings.Replace(create, `"op":"create"`, `"op":"delete"`, 1)
	badTime := strings.Replace(create, `"at":"2026-12-10T12:20:00Z"`, `"at":"yesterday"`, 1)
	noChanges := create + "\n" + strings.Replace(update, `,"changes":[{"field":"title","value":"Later"}]`, "", 1)
	roundTrip := create + "\n" + update
	for _, line := range []string{badV, badKind, noChanges, badTime, roundTrip} {
		f.Add(line)
	}
	f.Fuzz(func(t *testing.T, line string) {
		if len(line) > 2048 || strings.Count(line, "\n") > 8 {
			return
		}
		switch line {
		case badV, badKind, noChanges, badTime:
			if _, err := ticket.ReplayLog(opLine(line)); err == nil {
				t.Fatalf("ReplayLog accepted malformed line %q", line)
			}
		case roundTrip:
			checkCreateUpdateRoundTrip(t, line)
		default:
			checkReplayStable(t, line)
		}
	})
}

func opLine(line string) []byte {
	if strings.HasSuffix(line, "\n") {
		return []byte(line)
	}
	return []byte(line + "\n")
}

func checkCreateUpdateRoundTrip(t *testing.T, line string) {
	t.Helper()
	const (
		id        = "jobforge-k7m2qx4p-retry-storm"
		createdAt = "2026-12-10T12:20:00Z"
		updatedAt = "2026-12-10T13:20:00Z"
		body      = "body\n"
	)
	tickets, err := ticket.ReplayLog(opLine(line))
	if err != nil {
		t.Fatal(err)
	}
	if len(tickets) != 1 {
		t.Fatalf("got %d tickets, want 1", len(tickets))
	}
	got := tickets[0]
	if got.ID != id {
		t.Errorf("id = %q, want %q", got.ID, id)
	}
	if got.Repo != "jobforge" {
		t.Errorf("repo = %q, want %q", got.Repo, "jobforge")
	}
	if got.Title != "Later" {
		t.Errorf("title = %q, want %q", got.Title, "Later")
	}
	if got.Status != "open" {
		t.Errorf("status = %q, want %q", got.Status, "open")
	}
	if got.Body != body {
		t.Errorf("body = %q, want %q", got.Body, body)
	}
	if got.CreatedAt != createdAt {
		t.Errorf("created_at = %q, want %q", got.CreatedAt, createdAt)
	}
	if got.UpdatedAt != updatedAt {
		t.Errorf("updated_at = %q, want %q", got.UpdatedAt, updatedAt)
	}
	wantPath := "issues/jobforge/" + id + ".md"
	if got.Path != wantPath {
		t.Errorf("path = %q, want %q", got.Path, wantPath)
	}
	if got.Priority != "" || got.Branch != "" || got.ExternalID != "" || got.ExternalURL != "" || len(got.Tags) != 0 {
		t.Errorf("unset fields priority=%q branch=%q external_id=%q external_url=%q tags=%v, want empty", got.Priority, got.Branch, got.ExternalID, got.ExternalURL, got.Tags)
	}
}

func checkReplayStable(t *testing.T, line string) {
	t.Helper()
	data := opLine(line)
	first, err := ticket.ReplayLog(data)
	if err != nil {
		return
	}
	second, err := ticket.ReplayLog(data)
	if err != nil {
		t.Fatalf("ReplayLog(%q) second error = %v", line, err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Errorf("ReplayLog(%q) got %#v, want %#v", line, second, first)
	}
	for _, got := range first {
		if got.ID == "" || got.Repo == "" || got.Title == "" || !ticket.ValidStatus(got.Status) || got.CreatedAt == "" || got.UpdatedAt == "" {
			t.Errorf("ticket = %+v, want id, repo, title, status, and times", got)
		}
	}
}
