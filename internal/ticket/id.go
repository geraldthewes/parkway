package ticket

import (
	"fmt"
	"strconv"
	"strings"
)

// CanonicalID is the printed Ticket id: the Repo id, a hyphen, and the sequence.
// Sequences below 10000 are zero-padded to four digits.
func CanonicalID(repo string, seq int) string {
	if seq < 10000 {
		return fmt.Sprintf("%s-%04d", repo, seq)
	}
	return fmt.Sprintf("%s-%d", repo, seq)
}

// ParseID splits a Ticket id on its trailing hyphen.
// job-forge-10000 is Repo job-forge and sequence 10000.
// jobforge-0001 and jobforge-1 are the same Ticket.
func ParseID(id string) (repo string, seq int, err error) {
	i := strings.LastIndex(id, "-")
	if i <= 0 || i == len(id)-1 {
		return "", 0, fmt.Errorf("invalid ticket id %q", id)
	}
	digits := id[i+1:]
	for _, r := range digits {
		if r < '0' || r > '9' {
			return "", 0, fmt.Errorf("invalid ticket id %q", id)
		}
	}
	seq, err = strconv.Atoi(digits)
	if err != nil || seq < 1 {
		return "", 0, fmt.Errorf("invalid ticket id %q", id)
	}
	return id[:i], seq, nil
}
