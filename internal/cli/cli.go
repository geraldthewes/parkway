// Package cli is the pk process boundary: arguments, environment, stdout, stderr, and exit code.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
	"github.com/geraldthewes/parkway/internal/ticket"
)

// Run executes one pk invocation and never reads stdin.
// args are the arguments after the program name.
// env is the process environment in KEY=VALUE form.
func Run(args []string, env []string, stdout, stderr io.Writer) int {
	return RunIO(args, env, nil, stdout, stderr)
}

// RunIO is Run with an explicit stdin. A nil stdin is not a terminal.
// Confirmation questions are read from stdin and written to stderr.
func RunIO(args []string, env []string, stdin io.Reader, stdout, stderr io.Writer) int {
	asJSON, args := extractJSON(args)
	if len(args) == 0 {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, usageText()))
	}
	switch args[0] {
	case "repo":
		return runRepo(args[1:], env, stdout, stderr, asJSON)
	case "new":
		return runNew(args[1:], env, stdout, stderr, asJSON)
	case "list":
		return runList(args[1:], env, stdout, stderr, asJSON)
	case "show":
		return runShow(args[1:], env, stdout, stderr, asJSON)
	case "reindex":
		return runReindex(args[1:], env, stdout, stderr, asJSON)
	case "update":
		return runUpdate(args[1:], env, stdin, stdout, stderr, asJSON)
	case "tag":
		return runTag(args[1:], env, stdout, stderr, asJSON)
	case "search":
		return runSearch(args[1:], env, stdout, stderr, asJSON)
	case "promote":
		return runPromote(args[1:], env, stdout, stderr, asJSON)
	default:
		msg := fmt.Sprintf("pk %s: unknown command\n\n%s", args[0], usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
}

func runNew(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	repoID, title, err := parseNew(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	tkt, err := ticket.Create(home, repoID, title, syncHome)
	if err != nil {
		if tkt.ID != "" {
			return fail(stdout, stderr, asJSON, namedTicket(err, tkt.ID))
		}
		return fail(stdout, stderr, asJSON, err)
	}
	var warnings []string
	if tkt.Warning != "" {
		fmt.Fprintf(stderr, "warning: %s\n", tkt.Warning)
		warnings = []string{tkt.Warning}
	}
	if asJSON {
		return writeOK(stdout, stderr, warnings, ticketData{Ticket: showJSON(tkt)})
	}
	fmt.Fprintf(stdout, "%s\n", tkt.ID)
	return 0
}

func runRepo(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	if len(args) == 0 {
		msg := fmt.Sprintf("pk repo: command required\n\n%s", usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	switch args[0] {
	case "add":
		return runRepoAdd(args[1:], env, stdout, stderr, asJSON)
	case "list":
		return runRepoList(args[1:], env, stdout, stderr, asJSON)
	case "info":
		return runRepoInfo(args[1:], env, stdout, stderr, asJSON)
	default:
		msg := fmt.Sprintf("pk repo %s: unknown command\n\n%s", args[0], usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
}

func runRepoAdd(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	id, gitURL, err := parseRepoAdd(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	repo, err := registry.Add(home, id, gitURL)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if asJSON {
		return writeSuccess(stdout, stderr, repo)
	}
	fmt.Fprintf(stdout, "%s\t%s\n", repo.ID, repo.GitURL)
	return 0
}

func extractJSON(args []string) (bool, []string) {
	asJSON := false
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if valuedFlag(a) {
			out = append(out, a)
			if i+1 < len(args) {
				i++
				out = append(out, args[i])
			}
			continue
		}
		if a == "--json" {
			asJSON = true
			continue
		}
		out = append(out, a)
	}
	return asJSON, out
}

func valuedFlag(a string) bool {
	switch a {
	case "--git-url", "--status", "--tag", "--priority", "--type",
		"--title", "--add-tag", "--remove-tag", "--branch",
		"--external-id", "--external-url", "--append", "--repo":
		return true
	default:
		return false
	}
}

type envelope struct {
	OK       bool       `json:"ok"`
	Warnings []string   `json:"warnings"`
	Data     any        `json:"data,omitempty"`
	Error    *errorBody `json:"error,omitempty"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type repoData struct {
	Repo repoJSON `json:"repo"`
}

type repoJSON struct {
	ID     string `json:"id"`
	GitURL string `json:"git_url"`
}

func writeSuccess(stdout, stderr io.Writer, repo registry.Repo) int {
	return writeOK(stdout, stderr, nil, repoData{Repo: repoJSON{
		ID:     repo.ID,
		GitURL: repo.GitURL,
	}})
}

func namedTicket(err error, id string) error {
	msg := fmt.Sprintf("ticket %s: %s", id, err.Error())
	var pe *pkerr.Error
	if errors.As(err, &pe) {
		return pkerr.New(pe.Code, msg)
	}
	return pkerr.New(pkerr.IO, msg)
}

type ticketData struct {
	Ticket showObject `json:"ticket"`
}

type showObject struct {
	ID          string   `json:"id"`
	Repo        string   `json:"repo"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	Priority    *string  `json:"priority"`
	Type        *string  `json:"type"`
	Tags        []string `json:"tags"`
	Branch      *string  `json:"branch"`
	ExternalID  *string  `json:"external_id"`
	ExternalURL *string  `json:"external_url"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	Body        string   `json:"body"`
	Path        string   `json:"path"`
}

func showJSON(tkt ticket.Ticket) showObject {
	tags := tkt.Tags
	if tags == nil {
		tags = []string{}
	}
	return showObject{
		ID:          tkt.ID,
		Repo:        tkt.Repo,
		Title:       tkt.Title,
		Status:      tkt.Status,
		Priority:    optional(tkt.Priority),
		Type:        optional(tkt.Type),
		Tags:        tags,
		Branch:      optional(tkt.Branch),
		ExternalID:  optional(tkt.ExternalID),
		ExternalURL: optional(tkt.ExternalURL),
		CreatedAt:   tkt.CreatedAt,
		UpdatedAt:   tkt.UpdatedAt,
		Body:        tkt.Body,
		Path:        tkt.Path,
	}
}

func optional(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func writeOK(stdout, stderr io.Writer, warnings []string, data any) int {
	env := envelope{OK: true, Warnings: warnings, Data: data}
	if err := writeJSON(stdout, env); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	return 0
}

func fail(stdout, stderr io.Writer, asJSON bool, err error) int {
	var pe *pkerr.Error
	if !errors.As(err, &pe) {
		pe = pkerr.New(pkerr.IO, err.Error())
	}
	exit := 1
	if pe.Code == pkerr.Usage {
		exit = 2
	}
	if asJSON {
		env := envelope{
			OK:       false,
			Warnings: []string{},
			Error:    &errorBody{Code: pe.Code, Message: pe.Msg},
		}
		if werr := writeJSON(stdout, env); werr != nil {
			fmt.Fprintf(stderr, "%s\n%v\n", pe.Msg, werr)
			return 1
		}
		return exit
	}
	if strings.HasSuffix(pe.Msg, "\n") {
		fmt.Fprint(stderr, pe.Msg)
	} else {
		fmt.Fprintln(stderr, pe.Msg)
	}
	return exit
}

func writeJSON(w io.Writer, env envelope) error {
	if env.Warnings == nil {
		env.Warnings = []string{}
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(env)
}

func homeFrom(env []string) (string, error) {
	if v, ok := envGet(env, "PARKWAY_HOME"); ok && v != "" {
		return v, nil
	}
	home, ok := envGet(env, "HOME")
	if !ok || home == "" {
		return "", errors.New("PARKWAY_HOME is unset and HOME is empty")
	}
	return filepath.Join(home, ".parkway"), nil
}

func envGet(env []string, key string) (string, bool) {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix), true
		}
	}
	return "", false
}

func parseNew(args []string) (string, string, error) {
	var repoID, title string
	n := 0
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			return "", "", fmt.Errorf("pk new: unknown flag %s", a)
		}
		switch n {
		case 0:
			repoID = a
		case 1:
			title = a
		default:
			return "", "", errors.New("pk new: unexpected argument")
		}
		n++
	}
	if n < 1 {
		return "", "", errors.New("pk new: repo is required")
	}
	if n < 2 {
		return "", "", errors.New("pk new: title is required")
	}
	return repoID, title, nil
}

func parseRepoAdd(args []string) (string, string, error) {
	var id, gitURL string
	sawID := false
	sawURL := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--git-url":
			if i+1 >= len(args) {
				return "", "", errors.New("pk repo add: --git-url requires a value")
			}
			i++
			gitURL = args[i]
			sawURL = true
		case strings.HasPrefix(a, "--git-url="):
			gitURL = strings.TrimPrefix(a, "--git-url=")
			sawURL = true
		case strings.HasPrefix(a, "--"):
			return "", "", fmt.Errorf("pk repo add: unknown flag %s", a)
		default:
			if sawID {
				return "", "", errors.New("pk repo add: unexpected argument")
			}
			id = a
			sawID = true
		}
	}
	if !sawID {
		return "", "", errors.New("pk repo add: repo id is required")
	}
	if !sawURL {
		return "", "", errors.New("pk repo add: --git-url is required")
	}
	return id, gitURL, nil
}

func usageText() string {
	return `usage: pk [--json] <command>

commands:
  repo add <id> --git-url <url>
  repo list
  repo info <repo>
  new <repo> <title>
  list <repo>
  show <id>
  update <id>
  tag create <repo> <tag>
  tag list <repo>
  tag delete <repo> <tag>
  search <query>
  promote <id>
  reindex
`
}
