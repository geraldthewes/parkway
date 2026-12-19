package ticket

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/geraldthewes/parkway/internal/giturl"
	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
)

// builtinBody is the spec's template when templates/default.md is missing.
const builtinBody = "## Context\n\n## Technical Details & Observations\n\n## Tracker Promotion Draft\n"

// Ticket is the show record for one Ticket file.
type Ticket struct {
	ID          string
	Repo        string
	Title       string
	Status      string
	Priority    string
	Type        string
	Tags        []string
	Branch      string
	ExternalID  string
	ExternalURL string
	CreatedAt   string
	UpdatedAt   string
	Body        string
	Path        string
	// Warning is empty when the checkout matches the Repo, or when there is no checkout.
	// It is not written into the Ticket file.
	Warning string
}

type frontmatter struct {
	ID          string   `yaml:"id"`
	Repo        string   `yaml:"repo"`
	Title       string   `yaml:"title"`
	Status      string   `yaml:"status"`
	Priority    string   `yaml:"priority,omitempty"`
	Type        string   `yaml:"type,omitempty"`
	Tags        []string `yaml:"tags,omitempty"`
	Branch      string   `yaml:"branch,omitempty"`
	ExternalID  string   `yaml:"external_id,omitempty"`
	ExternalURL string   `yaml:"external_url,omitempty"`
	CreatedAt   string   `yaml:"created_at"`
	UpdatedAt   string   `yaml:"updated_at"`
}

// Create mints a Ticket id, appends a create op, and projects the file and the index.
// project runs inside the lock after the op is durable. A failed projection
// returns the Ticket so the caller can name its id. repos.toml does not change.
func Create(home, repoID, title string, project func(string) error) (Ticket, error) {
	title, err := normalizeTitle(title)
	if err != nil {
		return Ticket{}, err
	}
	if _, err := os.Stat(filepath.Join(home, "repos.toml")); errors.Is(err, os.ErrNotExist) {
		return Ticket{}, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repoID))
	} else if err != nil {
		return Ticket{}, err
	}
	tkt, gitURL, err := allocate(home, repoID, title, project)
	if err != nil {
		return tkt, err
	}
	tkt.Warning = checkoutWarning(tkt.Repo, gitURL)
	return tkt, nil
}

func allocate(home, repoID, title string, project func(string) error) (tkt Ticket, gitURL string, err error) {
	unlock, err := registry.Lock(home)
	if err != nil {
		return Ticket{}, "", err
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

	repos, err := registry.Load(home)
	if err != nil {
		return Ticket{}, "", err
	}
	idx := -1
	for i := range repos {
		if repos[i].ID == repoID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Ticket{}, "", pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repoID))
	}

	body, err := ensureTemplate(home)
	if err != nil {
		return Ticket{}, "", err
	}

	repo := repos[idx]
	id, err := mintID(home, repo.ID, title)
	if err != nil {
		return Ticket{}, "", err
	}
	stamp := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	tkt = Ticket{
		ID:        id,
		Repo:      repo.ID,
		Title:     title,
		Status:    "open",
		CreatedAt: stamp,
		UpdatedAt: stamp,
		Body:      string(body),
		Path:      path.Join("issues", repo.ID, id+".md"),
	}
	if err = appendCreate(home, tkt); err != nil {
		return Ticket{}, "", err
	}
	if err = WriteProjected(home, tkt); err != nil {
		return tkt, repo.GitURL, err
	}
	if project != nil {
		if err = project(home); err != nil {
			return tkt, repo.GitURL, err
		}
	}
	return tkt, repo.GitURL, nil
}

func mintID(home, repo, title string) (string, error) {
	slug := Slug(title)
	used, err := loggedIDs(home)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "issues", repo)
	for range 8 {
		suffix, err := newSuffix()
		if err != nil {
			return "", err
		}
		id := CanonicalID(repo, suffix, slug)
		if _, ok := used[id]; ok {
			continue
		}
		missing, err := pathMissing(filepath.Join(dir, id+".md"))
		if err != nil {
			return "", err
		}
		if missing {
			return id, nil
		}
	}
	return "", fmt.Errorf("could not mint a ticket id for %s", repo)
}

func normalizeTitle(title string) (string, error) {
	if strings.ContainsAny(title, "\r\n") {
		return "", pkerr.New(pkerr.Invalid, "title contains a newline")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return "", pkerr.New(pkerr.Invalid, "title is empty")
	}
	return title, nil
}

func checkoutWarning(repoID, gitURL string) string {
	out, err := gitOutput("rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(out) != "true" {
		return ""
	}
	remoteOut, err := gitOutput("remote")
	if err != nil {
		return ""
	}
	want, err := giturl.ComparisonKey(gitURL)
	if err != nil {
		return ""
	}
	for _, name := range splitLines(remoteOut) {
		urlOut, err := gitOutput("remote", "get-url", name)
		if err != nil {
			return ""
		}
		key, err := giturl.ComparisonKey(strings.TrimSpace(urlOut))
		if err != nil {
			continue
		}
		if key == want {
			return ""
		}
	}
	return fmt.Sprintf("checkout remotes do not match %s (%s)", repoID, gitURL)
}

func gitOutput(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func splitLines(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\n")
	lines := make([]string, 0, len(parts))
	for _, line := range parts {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func render(tkt Ticket, body []byte) ([]byte, error) {
	raw, err := marshalFront(tkt)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(raw)
	buf.WriteString("---\n\n")
	buf.Write(body)
	return buf.Bytes(), nil
}

// marshalFront writes frontmatter in canonical key order.
// Unset priority, type, tags, branch, external_id, and external_url are omitted.
func marshalFront(tkt Ticket) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	err := enc.Encode(frontmatter{
		ID:          tkt.ID,
		Repo:        tkt.Repo,
		Title:       tkt.Title,
		Status:      tkt.Status,
		Priority:    tkt.Priority,
		Type:        tkt.Type,
		Tags:        tkt.Tags,
		Branch:      tkt.Branch,
		ExternalID:  tkt.ExternalID,
		ExternalURL: tkt.ExternalURL,
		CreatedAt:   tkt.CreatedAt,
		UpdatedAt:   tkt.UpdatedAt,
	})
	if err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	raw := buf.Bytes()
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		raw = append(raw, '\n')
	}
	return raw, nil
}

func ensureTemplate(home string) ([]byte, error) {
	dir := filepath.Join(home, "templates")
	tmpl := filepath.Join(dir, "default.md")
	data, err := os.ReadFile(tmpl)
	if err == nil {
		return data, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := mkdir0700(dir); err != nil {
		return nil, err
	}
	if err := registry.WriteAtomic(tmpl, []byte(builtinBody)); err != nil {
		return nil, err
	}
	return []byte(builtinBody), nil
}

func mkdir0700(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}
