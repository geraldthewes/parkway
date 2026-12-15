package ticket_test

import (
	"testing"

	"github.com/geraldthewes/parkway/internal/ticket"
)

func TestParseIDSplitsAtTheFirstHyphen(t *testing.T) {
	repo, suffix, slug, err := ticket.ParseID("jobforge-k7m2qx4p-retry-storm")
	if err != nil {
		t.Fatal(err)
	}
	if repo != "jobforge" || suffix != "k7m2qx4p" || slug != "retry-storm" {
		t.Fatalf("got %s %s %s", repo, suffix, slug)
	}
	if ticket.CanonicalID(repo, suffix, slug) != "jobforge-k7m2qx4p-retry-storm" {
		t.Fatalf("canonical = %s", ticket.CanonicalID(repo, suffix, slug))
	}
}

func TestParseIDAcceptsSingleCharacterSlug(t *testing.T) {
	const id = "jobforge-k7m2qx4p-a"
	repo, suffix, slug, err := ticket.ParseID(id)
	if err != nil {
		t.Fatal(err)
	}
	if repo != "jobforge" || suffix != "k7m2qx4p" || slug != "a" {
		t.Fatalf("ParseID(%q) = %s %s %s, want jobforge k7m2qx4p a", id, repo, suffix, slug)
	}
}

func TestParseIDAcceptsLetterRepo(t *testing.T) {
	repo, suffix, slug, err := ticket.ParseID("JF-aaaaaaaa-retry")
	if err != nil {
		t.Fatal(err)
	}
	if repo != "JF" || suffix != "aaaaaaaa" || slug != "retry" {
		t.Fatalf("got %s %s %s", repo, suffix, slug)
	}
}

func TestParseIDRejectsInvalidIDs(t *testing.T) {
	cases := []string{
		"jobforge",
		"jobforge-",
		"-k7m2qx4p-retry",
		"jobforge-k7m2qx4-retry",
		"jobforge-k7m2qx4p",
		"jobforge-k7m2qx4P-retry",
		"jobforge-k7m2qx4i-retry",
		"jobforge-k7m2qx4l-retry",
		"jobforge-k7m2qx4o-retry",
		"jobforge-k7m2qx4u-retry",
		"job-forge-k7m2qx4p-retry",
		"jobforge-k7m2qx4p-Retry",
		"jobforge-k7m2qx4p-",
		"jobforge-0001",
		"jobforge-1",
		"1forge-k7m2qx4p-retry",
	}
	for _, id := range cases {
		t.Run(id, func(t *testing.T) {
			repo, suffix, slug, err := ticket.ParseID(id)
			if err == nil {
				t.Fatalf("ParseID(%q) = %s %s %s, want error", id, repo, suffix, slug)
			}
		})
	}
}

func TestSlugSpelling(t *testing.T) {
	cases := []struct {
		title string
		want  string
	}{
		{title: "Retry storm", want: "retry-storm"},
		{title: "Worker retry storm when queue broker hiccups", want: "worker-retry-storm-when-queue-broker-hiccups"},
		{title: "Fix the API!", want: "fix-the-api"},
		{title: "Don't stop", want: "dont-stop"},
		{title: "Réessayer", want: "reessayer"},
		{title: "rock & roll", want: "rock-roll"},
		{title: "???", want: "ticket"},
		{title: "C++", want: "c"},
		{title: "alpha beta gamma delta epsilon zeta eta theta iota", want: "alpha-beta-gamma-delta-epsilon-zeta-eta-theta"},
	}
	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			if got := ticket.Slug(tc.title); got != tc.want {
				t.Fatalf("Slug(%q) = %q (%d), want %q", tc.title, got, len(got), tc.want)
			}
		})
	}
}
