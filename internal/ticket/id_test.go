package ticket_test

import (
	"testing"

	"github.com/geraldthewes/parkway/internal/ticket"
)

func TestParseIDSplitsHyphenatedRepo(t *testing.T) {
	repo, seq, err := ticket.ParseID("job-forge-10000")
	if err != nil {
		t.Fatal(err)
	}
	if repo != "job-forge" || seq != 10000 {
		t.Fatalf("ParseID(job-forge-10000) = %q, %d", repo, seq)
	}
	if ticket.CanonicalID(repo, seq) != "job-forge-10000" {
		t.Fatalf("canonical = %s", ticket.CanonicalID(repo, seq))
	}
}

func TestPaddedAndBareSequenceAreTheSameTicket(t *testing.T) {
	paddedRepo, paddedSeq, err := ticket.ParseID("jobforge-0001")
	if err != nil {
		t.Fatal(err)
	}
	bareRepo, bareSeq, err := ticket.ParseID("jobforge-1")
	if err != nil {
		t.Fatal(err)
	}
	if paddedRepo != "jobforge" || bareRepo != "jobforge" || paddedSeq != 1 || bareSeq != 1 {
		t.Fatalf("padded = %q %d, bare = %q %d", paddedRepo, paddedSeq, bareRepo, bareSeq)
	}
	if ticket.CanonicalID("jobforge", paddedSeq) != "jobforge-0001" {
		t.Fatal("printed id is not canonical")
	}
}

func TestCanonicalIDPadsSequencesBelow10000(t *testing.T) {
	cases := []struct {
		seq  int
		want string
	}{
		{seq: 1, want: "jobforge-0001"},
		{seq: 9999, want: "jobforge-9999"},
		{seq: 10000, want: "jobforge-10000"},
	}
	for _, tc := range cases {
		got := ticket.CanonicalID("jobforge", tc.seq)
		if got != tc.want {
			t.Errorf("CanonicalID(jobforge, %d) = %q, want %q", tc.seq, got, tc.want)
		}
	}
}

func TestParseIDRejectsInvalidIDs(t *testing.T) {
	cases := []struct {
		name string
		id   string
	}{
		{name: "noHyphen", id: "jobforge"},
		{name: "trailingHyphen", id: "jobforge-"},
		{name: "leadingHyphen", id: "-1"},
		{name: "zeroSequence", id: "jobforge-0"},
		{name: "nonDigit", id: "jobforge-x"},
		{name: "canonicalZero", id: ticket.CanonicalID("jobforge", 0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, seq, err := ticket.ParseID(tc.id)
			if err == nil {
				t.Errorf("ParseID(%q) got %q, %d, nil, want error", tc.id, repo, seq)
			}
		})
	}
}
