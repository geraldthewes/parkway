package ticket

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/geraldthewes/parkway/internal/pkerr"
)

var stampPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:Z|\+00:00)$`)

// Read parses a Ticket file. rel is the path relative to PARKWAY_HOME.
// The frontmatter id and repo must equal that path. A file that cannot be
// read as the spec requires is a parse error that names rel.
func Read(rel string, data []byte) (Ticket, error) {
	repo, id, err := splitTicketPath(rel)
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	fm, body, err := splitFront(data)
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	fields, err := mappingFields(fm)
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	gotID, err := requireString(fields, "id")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	if gotID != id {
		return Ticket{}, parseFileErr(rel, fmt.Sprintf("id %q does not match path", gotID))
	}
	gotRepo, err := requireString(fields, "repo")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	if gotRepo != repo {
		return Ticket{}, parseFileErr(rel, fmt.Sprintf("repo %q does not match path", gotRepo))
	}
	title, err := requireString(fields, "title")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	if title == "" || strings.ContainsAny(title, "\r\n") {
		return Ticket{}, parseFileErr(rel, "invalid title")
	}
	status, err := requireString(fields, "status")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	if !ValidStatus(status) {
		return Ticket{}, parseFileErr(rel, fmt.Sprintf("invalid status %q", status))
	}
	priority, err := optionalString(fields, "priority")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	if priority != "" && !ValidPriority(priority) {
		return Ticket{}, parseFileErr(rel, fmt.Sprintf("invalid priority %q", priority))
	}
	typ, err := optionalString(fields, "type")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	if typ != "" {
		canon, ok := CanonicalType(typ)
		if !ok {
			return Ticket{}, parseFileErr(rel, fmt.Sprintf("invalid type %q", typ))
		}
		typ = canon
	}
	tags, err := decodeTags(fields["tags"])
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	branch, err := optionalString(fields, "branch")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	if strings.ContainsAny(branch, "\r\n") {
		return Ticket{}, parseFileErr(rel, "branch contains a newline")
	}
	externalID, err := optionalString(fields, "external_id")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	externalURL, err := optionalString(fields, "external_url")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	createdAt, err := requireStamp(fields, "created_at")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	updatedAt, err := requireStamp(fields, "updated_at")
	if err != nil {
		return Ticket{}, parseFileErr(rel, err.Error())
	}
	return Ticket{
		ID:          id,
		Repo:        repo,
		Title:       title,
		Status:      status,
		Priority:    priority,
		Type:        typ,
		Tags:        tags,
		Branch:      branch,
		ExternalID:  externalID,
		ExternalURL: externalURL,
		CreatedAt:   createdAt,
		UpdatedAt:   updatedAt,
		Body:        body,
		Path:        rel,
	}, nil
}

func parseFileErr(rel, msg string) error {
	return pkerr.New(pkerr.Parse, rel+": "+msg)
}

func splitTicketPath(rel string) (repo, id string, err error) {
	rest, ok := strings.CutPrefix(rel, "issues/")
	if !ok {
		return "", "", errors.New("not a ticket path")
	}
	repo, file, ok := strings.Cut(rest, "/")
	if !ok || repo == "" || strings.Contains(file, "/") {
		return "", "", errors.New("not a ticket path")
	}
	id, ok = strings.CutSuffix(file, ".md")
	if !ok || id == "" {
		return "", "", errors.New("not a ticket path")
	}
	gotRepo, _, _, err := ParseID(id)
	if err != nil || gotRepo != repo {
		return "", "", errors.New("not a ticket path")
	}
	return repo, id, nil
}

func splitFront(data []byte) (fm []byte, body string, err error) {
	text := string(data)
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return nil, "", errors.New("missing frontmatter")
	}
	fmText, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return nil, "", errors.New("missing closing frontmatter")
	}
	if strings.HasPrefix(body, "\n") {
		body = body[1:]
	}
	return []byte(fmText), body, nil
}

func mappingFields(fm []byte) (map[string]*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(fm, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return nil, errors.New("frontmatter must be a mapping")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode || len(root.Content)%2 != 0 {
		return nil, errors.New("frontmatter must be a mapping")
	}
	fields := make(map[string]*yaml.Node, len(root.Content)/2)
	for i := 0; i < len(root.Content); i += 2 {
		key := root.Content[i]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
			return nil, errors.New("frontmatter key must be a string")
		}
		fields[key.Value] = root.Content[i+1]
	}
	return fields, nil
}

func requireString(fields map[string]*yaml.Node, key string) (string, error) {
	node, ok := fields[key]
	if !ok || node == nil || node.Tag == "!!null" {
		return "", fmt.Errorf("missing %s", key)
	}
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", fmt.Errorf("%s must be a string", key)
	}
	return node.Value, nil
}

func optionalString(fields map[string]*yaml.Node, key string) (string, error) {
	node, ok := fields[key]
	if !ok || node == nil || node.Tag == "!!null" || node.Kind == 0 {
		return "", nil
	}
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", fmt.Errorf("%s must be a string", key)
	}
	return node.Value, nil
}

func requireStamp(fields map[string]*yaml.Node, key string) (string, error) {
	node, ok := fields[key]
	if !ok || node == nil || node.Tag == "!!null" {
		return "", fmt.Errorf("missing %s", key)
	}
	if node.Kind != yaml.ScalarNode || (node.Tag != "!!str" && node.Tag != "!!timestamp") {
		return "", fmt.Errorf("%s must be a timestamp", key)
	}
	if err := validStamp(node.Value); err != nil {
		return "", err
	}
	return node.Value, nil
}

func validStamp(s string) error {
	if !stampPattern.MatchString(s) {
		return fmt.Errorf("invalid timestamp %q", s)
	}
	if _, err := time.Parse("2006-01-02T15:04:05Z07:00", s); err != nil {
		return fmt.Errorf("invalid timestamp %q", s)
	}
	return nil
}

func decodeTags(node *yaml.Node) ([]string, error) {
	if node == nil || node.Kind == 0 || node.Tag == "!!null" {
		return []string{}, nil
	}
	if node.Kind != yaml.SequenceNode {
		return nil, errors.New("tags must be a sequence")
	}
	tags := make([]string, 0, len(node.Content))
	seen := make(map[string]struct{}, len(node.Content))
	for _, item := range node.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return nil, errors.New("invalid tag")
		}
		if item.Value == "" || strings.ContainsAny(item.Value, "\r\n") {
			return nil, fmt.Errorf("invalid tag %q", item.Value)
		}
		if _, ok := seen[item.Value]; ok {
			return nil, fmt.Errorf("duplicate tag %q", item.Value)
		}
		seen[item.Value] = struct{}{}
		tags = append(tags, item.Value)
	}
	return tags, nil
}

// ValidStatus reports whether s is one of the four stored statuses.
func ValidStatus(s string) bool {
	switch s {
	case "open", "in-progress", "completed", "closed":
		return true
	default:
		return false
	}
}

// ValidPriority reports whether s is one of the four priorities.
func ValidPriority(s string) bool {
	switch s {
	case "low", "medium", "high", "critical":
		return true
	default:
		return false
	}
}

// CanonicalType returns the stored lowercase Conventional Commits noun.
// The match is case-insensitive. An empty string and any other spelling fail.
func CanonicalType(s string) (string, bool) {
	switch strings.ToLower(s) {
	case "build", "chore", "ci", "docs", "feat", "fix", "perf", "refactor", "revert", "style", "test":
		return strings.ToLower(s), true
	default:
		return "", false
	}
}
