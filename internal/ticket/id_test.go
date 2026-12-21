package ticket_test

import (
	"strings"
	"testing"

	"github.com/geraldthewes/parkway/internal/ticket"
)

func TestParseIDSplitsAtTheFirstHyphen(t *testing.T) {
	const id = "jobforge-k7m2qx4p-retry-storm"
	repo, suffix, slug, err := ticket.ParseID(id)
	if err != nil {
		t.Fatal(err)
	}
	if repo != "jobforge" || suffix != "k7m2qx4p" || slug != "retry-storm" {
		t.Fatalf("ParseID(%q) = %s %s %s, want jobforge k7m2qx4p retry-storm", id, repo, suffix, slug)
	}
	if got := ticket.CanonicalID(repo, suffix, slug); got != id {
		t.Fatalf("CanonicalID(%q, %q, %q) = %q, want %q", repo, suffix, slug, got, id)
	}
}

func TestParseIDAccepts48CharacterSlug(t *testing.T) {
	slug := strings.Repeat("a", 48)
	id := "jobforge-k7m2qx4p-" + slug
	repo, suffix, got, err := ticket.ParseID(id)
	if err != nil {
		t.Fatal(err)
	}
	if repo != "jobforge" || suffix != "k7m2qx4p" || got != slug {
		t.Fatalf("ParseID(%q) = %s %s %s, want jobforge k7m2qx4p %s", id, repo, suffix, got, slug)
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
		t.Fatalf("ParseID(%q) = %s %s %s, want JF aaaaaaaa retry", "JF-aaaaaaaa-retry", repo, suffix, slug)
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
		"jobforge-k7m2qx4p-" + strings.Repeat("a", 49),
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
		{title: "Worker retry storm when queue broker hiccups", want: "worker-retry-storm-when-queue"},
		{title: "Fix the API!", want: "fix-the-api"},
		{title: "Don't stop", want: "dont-stop"},
		{title: "Réessayer", want: "reessayer"},
		{title: "rock & roll", want: "rock-roll"},
		{title: "???", want: "ticket"},
		{title: "C++", want: "c"},
		{title: "alpha beta gamma delta epsilon zeta eta theta iota", want: "alpha-beta-gamma-delta-epsilon"},
		{title: strings.Repeat("a", 32), want: strings.Repeat("a", 32)},
		{title: strings.Repeat("b", 33), want: strings.Repeat("b", 32)},
		{title: "ab " + strings.Repeat("a", 28) + " zzz", want: "ab-" + strings.Repeat("a", 28)},
		{title: "ab " + strings.Repeat("a", 29) + " zzz", want: "ab-" + strings.Repeat("a", 29)},
	}
	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			if got := ticket.Slug(tc.title); got != tc.want {
				t.Fatalf("Slug(%q) = %q (%d), want %q", tc.title, got, len(got), tc.want)
			}
		})
	}
}

func FuzzSlug(f *testing.F) {
	for _, title := range []string{
		"Retry storm",
		"Worker retry storm when queue broker hiccups",
		"Fix the API!",
		"Don't stop",
		"Réessayer",
		"rock & roll",
		"???",
		"C++",
		"alpha beta gamma delta epsilon zeta eta theta iota",
		"",
		"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz",
	} {
		f.Add(title)
	}
	f.Fuzz(func(t *testing.T, title string) {
		got := ticket.Slug(title)
		if got != "ticket" && (got == "" || len(got) > 32) {
			t.Fatalf("Slug(%q) = %q (%d), want length <= 32 or ticket", title, got, len(got))
		}
		if strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-") || strings.Contains(got, "--") {
			t.Fatalf("Slug(%q) = %q, want no leading, trailing, or doubled hyphens", title, got)
		}
		for _, r := range got {
			if r == '-' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				continue
			}
			t.Fatalf("Slug(%q) = %q, want charset [a-z0-9-]", title, got)
		}
	})
}
