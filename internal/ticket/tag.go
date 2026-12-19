package ticket

import (
	"fmt"
	"strings"

	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
)

// RegisteredRepos is the set of Repo ids in repos.toml.
// The set is empty when no Repo is registered. It is never nil.
func RegisteredRepos(home string) (map[string]struct{}, error) {
	repos, err := registry.Load(home)
	if err != nil {
		return nil, err
	}
	return repoSet(repos), nil
}

// CreateTag appends tag_create when repo does not already have tag.
// An existing Tag appends nothing. project runs inside the lock either way
// so a stale index can catch up. project must not take the same lock.
func CreateTag(home, repo, tag string, project func(string) error) (err error) {
	if err := validateTagName(repo, tag); err != nil {
		return err
	}
	repos, err := registry.Load(home)
	if err != nil {
		return err
	}
	if !repoKnown(repos, repo) {
		return pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repo))
	}
	return withLock(home, func() error {
		_, tags, err := readFold(home, repos)
		if err != nil {
			return err
		}
		if containsTag(tags[repo], tag) {
			return runProject(project, home)
		}
		if err := appendTag(home, repo, "tag_create", tag); err != nil {
			return err
		}
		return runProject(project, home)
	})
}

// DeleteTag appends tag_delete when repo has tag and no Open or In progress
// Ticket carries it. A missing Tag appends nothing.
func DeleteTag(home, repo, tag string, project func(string) error) (err error) {
	if err := validateTagName(repo, tag); err != nil {
		return err
	}
	repos, err := registry.Load(home)
	if err != nil {
		return err
	}
	if !repoKnown(repos, repo) {
		return pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repo))
	}
	return withLock(home, func() error {
		tickets, tags, err := readFold(home, repos)
		if err != nil {
			return err
		}
		if !containsTag(tags[repo], tag) {
			return pkerr.New(pkerr.NotFound, fmt.Sprintf("tag %q is not on repo %q", tag, repo))
		}
		if tagInUse(tickets, repo, tag) {
			return pkerr.New(pkerr.Conflict, fmt.Sprintf("tag %q is on an open or in-progress ticket", tag))
		}
		if err := appendTag(home, repo, "tag_delete", tag); err != nil {
			return err
		}
		return runProject(project, home)
	})
}

func validateTagName(repo, tag string) error {
	if tag == "" || strings.ContainsAny(tag, "\r\n") {
		return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid tag %q", tag))
	}
	if !validRepoID(repo) {
		return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid repo id %q", repo))
	}
	return nil
}

func withLock(home string, fn func() error) (err error) {
	unlock, err := registry.Lock(home)
	if err != nil {
		return err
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
	return fn()
}

func readFold(home string, repos []registry.Repo) ([]Ticket, map[string][]string, error) {
	data, _, err := ReadLog(home)
	if err != nil {
		return nil, nil, err
	}
	return Fold(data, repoSet(repos))
}

func runProject(project func(string) error, home string) error {
	if project == nil {
		return nil
	}
	return project(home)
}

func repoSet(repos []registry.Repo) map[string]struct{} {
	out := make(map[string]struct{}, len(repos))
	for _, repo := range repos {
		out[repo.ID] = struct{}{}
	}
	return out
}

func containsTag(tags []string, tag string) bool {
	for _, existing := range tags {
		if existing == tag {
			return true
		}
	}
	return false
}

func tagInUse(tickets []Ticket, repo, tag string) bool {
	for _, tkt := range tickets {
		if tkt.Repo != repo {
			continue
		}
		if tkt.Status != "open" && tkt.Status != "in-progress" {
			continue
		}
		if containsTag(tkt.Tags, tag) {
			return true
		}
	}
	return false
}
