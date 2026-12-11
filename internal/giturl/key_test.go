package giturl_test

import (
	"testing"

	"github.com/geraldthewes/parkway/internal/giturl"
)

func TestComparisonKeySpecExamples(t *testing.T) {
	ssh := giturl.Key{
		Scheme:   "ssh",
		Userinfo: "git",
		Host:     "github.com",
		Port:     "",
		Path:     "/org/jobforge",
	}
	same := []string{
		"git@github.com:org/jobforge.git",
		"ssh://git@github.com/org/jobforge",
		"ssh://git@GitHub.com/org/jobforge/",
	}
	for _, raw := range same {
		got, err := giturl.ComparisonKey(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if got != ssh {
			t.Fatalf("%q key = %+v, want %+v", raw, got, ssh)
		}
	}

	different := []struct {
		raw  string
		want giturl.Key
	}{
		{
			raw: "https://github.com/org/jobforge.git",
			want: giturl.Key{
				Scheme:   "https",
				Userinfo: "",
				Host:     "github.com",
				Port:     "",
				Path:     "/org/jobforge",
			},
		},
		{
			raw: "git@github.com:org/Jobforge.git",
			want: giturl.Key{
				Scheme:   "ssh",
				Userinfo: "git",
				Host:     "github.com",
				Port:     "",
				Path:     "/org/Jobforge",
			},
		},
		{
			raw: "git@github.com:gerald/jobforge.git",
			want: giturl.Key{
				Scheme:   "ssh",
				Userinfo: "git",
				Host:     "github.com",
				Port:     "",
				Path:     "/gerald/jobforge",
			},
		},
	}
	for _, tc := range different {
		got, err := giturl.ComparisonKey(tc.raw)
		if err != nil {
			t.Fatalf("%q: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("%q key = %+v, want %+v", tc.raw, got, tc.want)
		}
		if got == ssh {
			t.Fatalf("%q matched the jobforge ssh key", tc.raw)
		}
	}
}

func TestComparisonKeyIgnoresQueryAndFragment(t *testing.T) {
	want := giturl.Key{
		Scheme:   "https",
		Userinfo: "",
		Host:     "github.com",
		Port:     "",
		Path:     "/org/jobforge",
	}
	for _, raw := range []string{
		"https://github.com/org/jobforge.git",
		"https://github.com/org/jobforge.git?foo=1",
		"https://github.com/org/jobforge.git#bar",
		"https://github.com/org/jobforge.git?foo=1#bar",
	} {
		got, err := giturl.ComparisonKey(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if got != want {
			t.Fatalf("%q key = %+v, want %+v", raw, got, want)
		}
	}
}

func TestComparisonKeyTrimsWhitespaceAndPreservesTypedCase(t *testing.T) {
	got, err := giturl.ComparisonKey("  git@github.com:org/jobforge.git  ")
	if err != nil {
		t.Fatal(err)
	}
	want := giturl.Key{Scheme: "ssh", Userinfo: "git", Host: "github.com", Path: "/org/jobforge"}
	if got != want {
		t.Fatalf("trimmed key = %+v, want %+v", got, want)
	}

	got, err = giturl.ComparisonKey("Git@github.com:org/jobforge.git")
	if err != nil {
		t.Fatal(err)
	}
	want = giturl.Key{Scheme: "ssh", Userinfo: "Git", Host: "github.com", Path: "/org/jobforge"}
	if got != want {
		t.Fatalf("userinfo key = %+v, want %+v", got, want)
	}

	got, err = giturl.ComparisonKey("SSH://git@GitHub.com/org/jobforge.git")
	if err != nil {
		t.Fatal(err)
	}
	want = giturl.Key{Scheme: "ssh", Userinfo: "git", Host: "github.com", Path: "/org/jobforge"}
	if got != want {
		t.Fatalf("scheme case key = %+v, want %+v", got, want)
	}

	got, err = giturl.ComparisonKey("git@github.com:org/jobforge.GIT")
	if err != nil {
		t.Fatal(err)
	}
	want = giturl.Key{Scheme: "ssh", Userinfo: "git", Host: "github.com", Path: "/org/jobforge.GIT"}
	if got != want {
		t.Fatalf(".GIT key = %+v, want %+v", got, want)
	}
}

func TestComparisonKeyKeepsExplicitPortAndUserinfo(t *testing.T) {
	got, err := giturl.ComparisonKey("ssh://git@github.com:2222/org/jobforge.git")
	if err != nil {
		t.Fatal(err)
	}
	want := giturl.Key{Scheme: "ssh", Userinfo: "git", Host: "github.com", Port: "2222", Path: "/org/jobforge"}
	if got != want {
		t.Fatalf("port key = %+v, want %+v", got, want)
	}

	got, err = giturl.ComparisonKey("ssh://github.com/org/jobforge")
	if err != nil {
		t.Fatal(err)
	}
	want = giturl.Key{Scheme: "ssh", Userinfo: "", Host: "github.com", Path: "/org/jobforge"}
	if got != want {
		t.Fatalf("no-user key = %+v, want %+v", got, want)
	}

	got, err = giturl.ComparisonKey("github.com:org/jobforge.git")
	if err != nil {
		t.Fatal(err)
	}
	want = giturl.Key{Scheme: "ssh", Userinfo: "", Host: "github.com", Path: "/org/jobforge"}
	if got != want {
		t.Fatalf("scp without user key = %+v, want %+v", got, want)
	}
}

func TestComparisonKeyDropsGitSuffixBeforeSlashes(t *testing.T) {
	got, err := giturl.ComparisonKey("ssh://git@github.com/org/jobforge.git/")
	if err != nil {
		t.Fatal(err)
	}
	want := giturl.Key{Scheme: "ssh", Userinfo: "git", Host: "github.com", Path: "/org/jobforge.git"}
	if got != want {
		t.Fatalf("key = %+v, want %+v", got, want)
	}
}

func TestComparisonKeyRejectsMissingSchemeOrHost(t *testing.T) {
	for _, raw := range []string{
		"",
		"   ",
		"not a url",
		"/org/jobforge",
		"http://",
		"ssh:///org/jobforge",
		"file:///tmp/jobforge",
	} {
		if _, err := giturl.ComparisonKey(raw); err == nil {
			t.Errorf("%q: expected an error", raw)
		}
	}
}
