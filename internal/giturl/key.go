// Package giturl computes the comparison key for a git remote URL.
package giturl

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Key is the sameness key for a git URL. The stored spelling is separate.
type Key struct {
	Scheme   string
	Userinfo string
	Host     string
	Port     string
	Path     string
}

// scpLike matches [user@]host:path for git remotes that omit a scheme.
var scpLike = regexp.MustCompile(`^(?:([^\s@:/]+)@)?([^\s:/]+):(.+)$`)

// ComparisonKey implements the spec's URL sameness rule.
// The caller stores the typed string; only this key is compared.
func ComparisonKey(raw string) (Key, error) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "://") {
		if rewritten, ok := rewriteSCP(s); ok {
			s = rewritten
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return Key{}, fmt.Errorf("git url: %w", err)
	}
	if u.Scheme == "" || u.Hostname() == "" {
		return Key{}, errors.New("git url has no scheme or host")
	}
	userinfo := ""
	if u.User != nil {
		userinfo = u.User.String()
	}
	return Key{
		Scheme:   strings.ToLower(u.Scheme),
		Userinfo: userinfo,
		Host:     strings.ToLower(u.Hostname()),
		Port:     u.Port(),
		Path:     normalizePath(u.Path),
	}, nil
}

func rewriteSCP(s string) (string, bool) {
	m := scpLike.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	user, host, path := m[1], m[2], m[3]
	var b strings.Builder
	b.WriteString("ssh://")
	if user != "" {
		b.WriteString(user)
		b.WriteByte('@')
	}
	b.WriteString(host)
	if !strings.HasPrefix(path, "/") {
		b.WriteByte('/')
	}
	b.WriteString(path)
	return b.String(), true
}

func normalizePath(path string) string {
	if strings.HasSuffix(path, ".git") {
		path = strings.TrimSuffix(path, ".git")
	}
	return strings.TrimRight(path, "/")
}
