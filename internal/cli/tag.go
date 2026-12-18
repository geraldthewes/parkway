package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/geraldthewes/parkway/internal/index"
	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/registry"
	"github.com/geraldthewes/parkway/internal/ticket"
)

func runTag(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	if len(args) == 0 {
		msg := fmt.Sprintf("pk tag: command required\n\n%s", usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
	switch args[0] {
	case "create":
		return runTagCreate(args[1:], env, stdout, stderr, asJSON)
	case "list":
		return runTagList(args[1:], env, stdout, stderr, asJSON)
	case "delete":
		return runTagDelete(args[1:], env, stdout, stderr, asJSON)
	default:
		msg := fmt.Sprintf("pk tag %s: unknown command\n\n%s", args[0], usageText())
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, msg))
	}
}

func runTagCreate(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	repo, tag, err := parseTagPair("create", args)
	if err != nil {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, err.Error()+"\n\n"+usageText()))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if err := ticket.CreateTag(home, repo, tag, syncHome); err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	return writeTag(stdout, stderr, asJSON, tag)
}

func runTagDelete(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	repo, tag, err := parseTagPair("delete", args)
	if err != nil {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, err.Error()+"\n\n"+usageText()))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if err := ticket.DeleteTag(home, repo, tag, syncHome); err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	return writeTag(stdout, stderr, asJSON, tag)
}

func runTagList(args []string, env []string, stdout, stderr io.Writer, asJSON bool) int {
	repo, err := parseTagList(args)
	if err != nil {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.Usage, err.Error()+"\n\n"+usageText()))
	}
	home, err := homeFrom(env)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	repos, err := registry.Load(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if _, ok := findRepo(repos, repo); !ok {
		return fail(stdout, stderr, asJSON, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown repo %q", repo)))
	}
	if err := syncHome(home); err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	store, err := index.Open(home)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	tags, err := store.RepoTags(repo)
	err = closeIndex(store, err)
	if err != nil {
		return fail(stdout, stderr, asJSON, err)
	}
	if tags == nil {
		tags = []string{}
	}
	if asJSON {
		return writeOK(stdout, stderr, nil, tagList{Tags: tags})
	}
	for _, tag := range tags {
		fmt.Fprintf(stdout, "%s\n", tag)
	}
	return 0
}

func writeTag(stdout, stderr io.Writer, asJSON bool, tag string) int {
	if asJSON {
		return writeOK(stdout, stderr, nil, tagName{Tag: tag})
	}
	fmt.Fprintf(stdout, "%s\n", tag)
	return 0
}

type tagName struct {
	Tag string `json:"tag"`
}

type tagList struct {
	Tags []string `json:"tags"`
}

func parseTagPair(cmd string, args []string) (string, string, error) {
	var repo, tag string
	n := 0
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			return "", "", fmt.Errorf("pk tag %s: unknown flag %s", cmd, a)
		}
		switch n {
		case 0:
			repo = a
		case 1:
			tag = a
		default:
			return "", "", fmt.Errorf("pk tag %s: unexpected argument", cmd)
		}
		n++
	}
	if n < 1 {
		return "", "", fmt.Errorf("pk tag %s: repo is required", cmd)
	}
	if n < 2 {
		return "", "", fmt.Errorf("pk tag %s: tag is required", cmd)
	}
	return repo, tag, nil
}

func parseTagList(args []string) (string, error) {
	var repo string
	n := 0
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			return "", fmt.Errorf("pk tag list: unknown flag %s", a)
		}
		if n > 0 {
			return "", errors.New("pk tag list: unexpected argument")
		}
		repo = a
		n++
	}
	if n < 1 {
		return "", errors.New("pk tag list: repo is required")
	}
	return repo, nil
}
