package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/geraldthewes/parkway/internal/index"
	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
	"github.com/geraldthewes/parkway/internal/ticket"
)

func runPromote(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	id, err := parsePromote(args)
	if err != nil {
		msg := fmt.Sprintf("%s\n\n%s", err.Error(), usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	repo, _, _, err := ticket.ParseID(id)
	if err != nil {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid ticket id %q", id)))
	}
	canonical := id
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	repos, err := registry.Load(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	reg, ok := findRepo(repos, repo)
	if !ok {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", canonical)))
	}
	store, err := index.Open(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	var tkt ticket.Ticket
	err = store.SyncRepo(home, repo, canonical)
	if err == nil {
		tkt, err = store.Ticket(canonical)
	}
	err = closeIndex(store, err)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if asJSON {
		return writeOK(stdout, stderr, nil, promoteData{Payload: promotePayloadFrom(tkt, reg.GitURL)})
	}
	if err := writePromoteText(stdout, tkt, reg.GitURL); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	return 0
}

type promoteData struct {
	Payload promotePayload `json:"payload"`
}

type promotePayload struct {
	ID          string   `json:"id"`
	Repo        string   `json:"repo"`
	GitURL      string   `json:"git_url"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	Priority    *string  `json:"priority"`
	Type        *string  `json:"type"`
	Tags        []string `json:"tags"`
	Branch      *string  `json:"branch"`
	ExternalID  *string  `json:"external_id"`
	ExternalURL *string  `json:"external_url"`
	Body        string   `json:"body"`
}

func promotePayloadFrom(tkt ticket.Ticket, gitURL string) promotePayload {
	tags := tkt.Tags
	if tags == nil {
		tags = []string{}
	}
	return promotePayload{
		ID:          tkt.ID,
		Repo:        tkt.Repo,
		GitURL:      gitURL,
		Title:       tkt.Title,
		Status:      tkt.Status,
		Priority:    optional(tkt.Priority),
		Type:        optional(tkt.Type),
		Tags:        tags,
		Branch:      optional(tkt.Branch),
		ExternalID:  optional(tkt.ExternalID),
		ExternalURL: optional(tkt.ExternalURL),
		Body:        tkt.Body,
	}
}

func parsePromote(args []string) (string, error) {
	if len(args) == 0 {
		return "", errors.New("pk promote: ticket id is required")
	}
	var id string
	saw := false
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			return "", fmt.Errorf("pk promote: unknown flag %s", a)
		}
		if saw {
			return "", errors.New("pk promote: unexpected argument")
		}
		id = a
		saw = true
	}
	return id, nil
}

func writePromoteText(w io.Writer, tkt ticket.Ticket, gitURL string) error {
	tags, err := promoteTags(tkt.Tags)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "id: %s\nrepo: %s\ngit_url: %s\ntitle: %s\nstatus: %s\npriority: %s\ntype: %s\ntags: %s\nbranch: %s\nexternal_id: %s\nexternal_url: %s\n\n%s",
		tkt.ID,
		tkt.Repo,
		gitURL,
		tkt.Title,
		tkt.Status,
		promoteValue(tkt.Priority),
		promoteValue(tkt.Type),
		tags,
		promoteValue(tkt.Branch),
		promoteValue(tkt.ExternalID),
		promoteValue(tkt.ExternalURL),
		tkt.Body,
	)
	return err
}

func promoteValue(v string) string {
	if v == "" {
		return "~"
	}
	return v
}

func promoteTags(tags []string) (string, error) {
	if tags == nil {
		tags = []string{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(tags); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
