// Package registry stores Repos in repos.toml under PARKWAY_HOME.
package registry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"

	"github.com/pelletier/go-toml/v2"

	"github.com/geraldthewes/parkway/internal/giturl"
	"github.com/geraldthewes/parkway/internal/pkerr"
)

// Repo is one registered git remote.
type Repo struct {
	ID     string `toml:"id"`
	GitURL string `toml:"git_url"`
	NextID int    `toml:"next_id"`
}

type document struct {
	Repos []Repo `toml:"repos"`
}

// Add registers id with the typed git URL, or refuses when that remote is taken.
func Add(home, id, gitURL string) (repo Repo, err error) {
	if !validID(id) {
		return Repo{}, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid repo id %q", id))
	}
	key, err := giturl.ComparisonKey(gitURL)
	if err != nil {
		return Repo{}, pkerr.New(pkerr.Invalid, err.Error())
	}
	if err = ensureHome(home); err != nil {
		return Repo{}, err
	}
	lockFile, err := openLock(home)
	if err != nil {
		return Repo{}, err
	}
	defer func() {
		if uerr := unlock(lockFile); uerr != nil {
			if err != nil {
				err = fmt.Errorf("%w (also unlocking: %v)", err, uerr)
				return
			}
			err = uerr
		}
	}()

	path := filepath.Join(home, "repos.toml")
	repos, err := load(path)
	if err != nil {
		return Repo{}, err
	}
	idIdx := -1
	keyIdx := -1
	for i, existing := range repos {
		existingKey, keyErr := giturl.ComparisonKey(existing.GitURL)
		if keyErr != nil {
			return Repo{}, pkerr.New(pkerr.Parse, fmt.Sprintf("repos.toml: repo %q: %s", existing.ID, keyErr.Error()))
		}
		if existing.ID == id {
			idIdx = i
		}
		if existingKey == key && keyIdx < 0 {
			keyIdx = i
		}
	}
	if keyIdx >= 0 && keyIdx != idIdx {
		return Repo{}, pkerr.New(pkerr.Conflict, fmt.Sprintf("remote already registered as %s", repos[keyIdx].ID))
	}
	if idIdx >= 0 && keyIdx != idIdx {
		return Repo{}, pkerr.New(pkerr.Conflict, fmt.Sprintf("repo %s is already registered with a different remote", id))
	}
	if idIdx >= 0 {
		repos[idIdx].GitURL = gitURL
		repo = repos[idIdx]
	} else {
		repo = Repo{ID: id, GitURL: gitURL, NextID: 1}
		repos = append(repos, repo)
	}
	if err = save(path, repos); err != nil {
		return Repo{}, err
	}
	return repo, nil
}

func validID(id string) bool {
	if id == "" || strings.HasSuffix(id, "-") {
		return false
	}
	for i, r := range id {
		if !isIDRune(r) {
			return false
		}
		if i == 0 && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func isIDRune(r rune) bool {
	return r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-')
}

func load(path string) ([]Repo, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc document
	if err := toml.Unmarshal(data, &doc); err != nil {
		return nil, pkerr.New(pkerr.Parse, fmt.Sprintf("repos.toml: %s", err.Error()))
	}
	seen := make(map[string]struct{}, len(doc.Repos))
	for _, repo := range doc.Repos {
		if _, ok := seen[repo.ID]; ok {
			return nil, pkerr.New(pkerr.Parse, fmt.Sprintf("repos.toml: duplicate id %q", repo.ID))
		}
		seen[repo.ID] = struct{}{}
		if err := validateStored(repo); err != nil {
			return nil, err
		}
	}
	return doc.Repos, nil
}

func validateStored(repo Repo) error {
	if !validID(repo.ID) {
		return pkerr.New(pkerr.Parse, fmt.Sprintf("repos.toml: invalid id %q", repo.ID))
	}
	if _, err := giturl.ComparisonKey(repo.GitURL); err != nil {
		return pkerr.New(pkerr.Parse, fmt.Sprintf("repos.toml: repo %q: %s", repo.ID, err.Error()))
	}
	if repo.NextID < 1 {
		return pkerr.New(pkerr.Parse, fmt.Sprintf("repos.toml: repo %q: next_id must be at least 1", repo.ID))
	}
	return nil
}

// Lock takes the exclusive parkway.lock for the whole mutation.
func Lock(home string) (func() error, error) {
	f, err := openLock(home)
	if err != nil {
		return nil, err
	}
	return func() error { return unlock(f) }, nil
}

// Load reads repos.toml. A missing file is an empty list.
func Load(home string) ([]Repo, error) {
	return load(filepath.Join(home, "repos.toml"))
}

// Save writes repos.toml with a same-directory temp file, sync, and rename.
func Save(home string, repos []Repo) error {
	return save(filepath.Join(home, "repos.toml"), repos)
}

// WriteAtomic writes data to path with a same-directory temp file, sync, and rename.
func WriteAtomic(path string, data []byte) error {
	return writeAtomic(path, data)
}

func save(path string, repos []Repo) error {
	data, err := toml.Marshal(document{Repos: repos})
	if err != nil {
		return err
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return writeAtomic(path, data)
}

func ensureHome(home string) error {
	info, err := os.Stat(home)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", home)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return os.Chmod(home, 0o700)
}

func openLock(home string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(home, "parkway.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		return nil, closeFile(f, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, closeFile(f, err)
	}
	return f, nil
}

func unlock(f *os.File) error {
	errUnlock := syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return closeFile(f, errUnlock)
}

func closeFile(f *os.File, err error) error {
	if cerr := f.Close(); cerr != nil {
		if err != nil {
			return fmt.Errorf("%w (also closing: %v)", err, cerr)
		}
		return cerr
	}
	return err
}

func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pk-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if err := writeTemp(f, data); err != nil {
		return cleanupTemp(tmp, closeFile(f, err))
	}
	if err := f.Close(); err != nil {
		return cleanupTemp(tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return cleanupTemp(tmp, err)
	}
	return nil
}

func writeTemp(f *os.File, data []byte) error {
	if err := f.Chmod(0o600); err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}

func cleanupTemp(tmp string, err error) error {
	if rerr := os.Remove(tmp); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		return fmt.Errorf("%w (removing temp: %v)", err, rerr)
	}
	return err
}
