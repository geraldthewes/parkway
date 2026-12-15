package ticket_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/ticket"
)

const readStamp = "2026-12-10T12:20:00Z"

func TestReadRejectsInvalidFiles(t *testing.T) {
	const rel = "issues/jobforge/jobforge-00000001-ticket.md"
	cases := []struct {
		name string
		rel  string
		data string
	}{
		{
			name: "duplicateTags",
			rel:  rel,
			data: readYAML("jobforge-00000001-ticket", "T", "", readStamp, readStamp, "tags:\n  - bug\n  - bug\n"),
		},
		{
			name: "newlineInBranch",
			rel:  rel,
			data: readYAML("jobforge-00000001-ticket", "T", `"has\nnewline"`, readStamp, readStamp, ""),
		},
		{
			name: "invalidCreatedAt",
			rel:  rel,
			data: readYAML("jobforge-00000001-ticket", "T", "", "not-a-stamp", readStamp, ""),
		},
		{
			name: "missingCreatedAt",
			rel:  rel,
			data: readYAML("jobforge-00000001-ticket", "T", "", "", readStamp, ""),
		},
		{
			name: "invalidUpdatedAt",
			rel:  rel,
			data: readYAML("jobforge-00000001-ticket", "T", "", readStamp, "not-a-stamp", ""),
		},
		{
			name: "missingUpdatedAt",
			rel:  rel,
			data: readYAML("jobforge-00000001-ticket", "T", "", readStamp, "", ""),
		},
		{
			name: "newlineInTitle",
			rel:  rel,
			data: readYAML("jobforge-00000001-ticket", `"has\nnewline"`, "", readStamp, readStamp, ""),
		},
		{
			name: "nonCanonicalSpelling",
			rel:  "issues/jobforge/jobforge-1.md",
			data: readYAML("jobforge-00000001-ticket", "T", "", readStamp, readStamp, ""),
		},
		{
			name: "offsetTimestamp",
			rel:  rel,
			data: readYAML("jobforge-00000001-ticket", "T", "", "2026-12-10T12:20:00-05:00", readStamp, ""),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ticket.Read(tc.rel, []byte(tc.data))
			var pe *pkerr.Error
			if err == nil || !errors.As(err, &pe) || pe.Code != pkerr.Parse || !strings.Contains(err.Error(), tc.rel) {
				t.Errorf("Read(%q) err = %v, want parse error naming the path", tc.rel, err)
			}
		})
	}
}

func TestReadAcceptsUTCOffsetZero(t *testing.T) {
	const rel = "issues/jobforge/jobforge-00000001-ticket.md"
	const stamp = "2026-12-10T12:20:00+00:00"
	got, err := ticket.Read(rel, []byte(readYAML("jobforge-00000001-ticket", "T", "", stamp, stamp, "")))
	if err != nil {
		t.Fatal(err)
	}
	if got.CreatedAt != stamp || got.UpdatedAt != stamp {
		t.Fatalf("Read(%q) created_at=%q updated_at=%q, want %q", rel, got.CreatedAt, got.UpdatedAt, stamp)
	}
}

func TestReadAcceptsMinimalTicket(t *testing.T) {
	const rel = "issues/jobforge/jobforge-00000001-ticket.md"
	got, err := ticket.Read(rel, []byte(readYAML("jobforge-00000001-ticket", "T", "", readStamp, readStamp, "")))
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "T" || got.Path != rel {
		t.Errorf("got title %q path %q, want %q %q", got.Title, got.Path, "T", rel)
	}
}

func readYAML(id, title, branch, created, updated, tags string) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %s\n", id)
	b.WriteString("repo: jobforge\n")
	fmt.Fprintf(&b, "title: %s\n", title)
	b.WriteString("status: open\n")
	b.WriteString(tags)
	if branch != "" {
		fmt.Fprintf(&b, "branch: %s\n", branch)
	}
	if created != "" {
		fmt.Fprintf(&b, "created_at: %s\n", created)
	}
	if updated != "" {
		fmt.Fprintf(&b, "updated_at: %s\n", updated)
	}
	b.WriteString("---\n\n")
	return b.String()
}
