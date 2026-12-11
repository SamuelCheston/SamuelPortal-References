package refsync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type github struct {
	client *http.Client
	token  string
}

type githubError struct{ status int }

func (e githubError) Error() string { return fmt.Sprintf("GitHub HTTP %d", e.status) }

type repository struct {
	DefaultBranch string   `json:"default_branch"`
	Description   string   `json:"description"`
	Topics        []string `json:"topics"`
	PushedAt      string   `json:"pushed_at"`
	Language      string   `json:"language"`
	Archived      bool     `json:"archived"`
	Visibility    string   `json:"visibility"`
}

var repositoryPattern = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)$`)

func (g github) get(ctx context.Context, endpoint string, into any) error {
	address := "https://api.github.com" + endpoint
	for attempt := 0; attempt < 2; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return err
		}
		request.Header.Set("Accept", "application/vnd.github+json")
		request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if g.token != "" {
			request.Header.Set("Authorization", "Bearer "+g.token)
		}
		response, err := g.client.Do(request)
		if err != nil {
			return errors.New("GitHub request failed")
		}
		if response.StatusCode == 200 {
			err = json.NewDecoder(io.LimitReader(response.Body, 12<<20)).Decode(into)
			response.Body.Close()
			return err
		}
		response.Body.Close()
		if response.StatusCode < 500 || attempt == 1 {
			return githubError{response.StatusCode}
		}
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}
	}
	return errors.New("GitHub request failed")
}

func (g github) details(ctx context.Context, projectURL string) (repository, string, []string, error) {
	var metadata repository
	repo := repositoryPattern.FindStringSubmatch(projectURL)
	if repo == nil || repo[1] == "." || repo[1] == ".." || repo[2] == "." || repo[2] == ".." {
		return metadata, "", nil, errors.New("invalid GitHub repository URL")
	}
	endpoint := "/repos/" + repo[1] + "/" + repo[2]
	if err := g.get(ctx, endpoint, &metadata); err != nil {
		return metadata, "", nil, err
	}
	if metadata.DefaultBranch == "" {
		return metadata, endpoint, nil, errors.New("repository has no default branch")
	}
	var tree struct {
		Truncated bool
		Tree      []struct{ Path, Type string }
	}
	if err := g.get(ctx, endpoint+"/git/trees/"+url.PathEscape(metadata.DefaultBranch)+"?recursive=1", &tree); err != nil {
		return metadata, endpoint, nil, err
	}
	if tree.Truncated {
		return metadata, endpoint, nil, errors.New("GitHub file tree is truncated")
	}
	paths := []string{}
	for _, object := range tree.Tree {
		if object.Type == "blob" {
			paths = append(paths, object.Path)
		}
	}
	return metadata, endpoint, paths, nil
}

func githubPath(raw string) string {
	parts := strings.Split(raw, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (g github) text(ctx context.Context, repo, branch, file string) (string, error) {
	var response struct{ Content, Encoding string }
	if err := g.get(ctx, repo+"/contents/"+githubPath(file)+"?"+url.Values{"ref": {branch}}.Encode(), &response); err != nil {
		return "", err
	}
	if response.Encoding != "base64" {
		return "", errors.New("GitHub file does not have base64 content")
	}
	raw, err := base64.StdEncoding.DecodeString(response.Content)
	return string(raw), err
}
