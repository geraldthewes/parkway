package ticket

import (
	"crypto/rand"
	"fmt"
	"strings"
)

const suffixAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// CanonicalID is the printed Ticket id: Repo, Suffix, and Slug.
func CanonicalID(repo, suffix, slug string) string {
	return repo + "-" + suffix + "-" + slug
}

// ParseID splits a Ticket id at the first hyphen.
// The Repo id is letters only, so that hyphen is the Repo boundary.
// jobforge-k7m2qx4p-retry-storm is Repo jobforge, Suffix k7m2qx4p, Slug retry-storm.
func ParseID(id string) (repo, suffix, slug string, err error) {
	i := strings.IndexByte(id, '-')
	if i <= 0 || i == len(id)-1 {
		return "", "", "", fmt.Errorf("invalid ticket id %q", id)
	}
	repo = id[:i]
	if !validRepoID(repo) {
		return "", "", "", fmt.Errorf("invalid ticket id %q", id)
	}
	rest := id[i+1:]
	if len(rest) < 8+1+1 || rest[8] != '-' {
		return "", "", "", fmt.Errorf("invalid ticket id %q", id)
	}
	suffix = rest[:8]
	slug = rest[9:]
	if !validSuffix(suffix) || !validSlug(slug) {
		return "", "", "", fmt.Errorf("invalid ticket id %q", id)
	}
	return repo, suffix, slug, nil
}

func validRepoID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if r < 'A' || (r > 'Z' && r < 'a') || r > 'z' {
			return false
		}
	}
	return true
}

func validSuffix(s string) bool {
	if len(s) != 8 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !strings.ContainsRune(suffixAlphabet, rune(s[i])) {
			return false
		}
	}
	return true
}

func validSlug(s string) bool {
	if s == "" || len(s) > 48 || strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") || strings.Contains(s, "--") {
		return false
	}
	for _, r := range s {
		switch {
		case r == '-', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

func newSuffix() (string, error) {
	var raw [5]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	n := uint64(raw[0]) | uint64(raw[1])<<8 | uint64(raw[2])<<16 | uint64(raw[3])<<24 | uint64(raw[4])<<32
	var buf [8]byte
	for i := range buf {
		buf[i] = suffixAlphabet[n&31]
		n >>= 5
	}
	return string(buf[:]), nil
}
