package refsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

const generatedPath = "content/references/generated"

type project struct {
	Name        string
	DisplayName string
	Repository  string
	Aliases     []string
}

type projectConfig struct {
	Version  int
	Projects []project
}

type sourceShard struct {
	File     string `json:"file"`
	Language string `json:"lang"`
	Status   string `json:"status"`
}

type topicState struct {
	Status        string       `json:"status"`
	LastAttemptAt string       `json:"lastAttemptAt,omitempty"`
	LastSuccessAt string       `json:"lastSuccessAt,omitempty"`
	File          string       `json:"file,omitempty"`
	Bytes         int          `json:"bytes,omitempty"`
	Sources       []string     `json:"sources,omitempty"`
	SourceURL     string       `json:"sourceUrl,omitempty"`
	Language      string       `json:"lang,omitempty"`
	ContentStatus string       `json:"contentStatus,omitempty"`
	SourceShard   *sourceShard `json:"sourceShard,omitempty"`
	Reason        string       `json:"reason,omitempty"`
}

type projectState struct {
	Status        string                `json:"status"`
	LastAttemptAt string                `json:"lastAttemptAt,omitempty"`
	LastSuccessAt string                `json:"lastSuccessAt,omitempty"`
	Topics        map[string]topicState `json:"topics"`
	Missing       []string              `json:"missing"`
	Warnings      []string              `json:"warnings"`
}

type queueEntry struct {
	Project       string `json:"project"`
	Topic         string `json:"topic"`
	File          string `json:"file"`
	SourceURL     string `json:"sourceUrl"`
	LastSuccessAt string `json:"lastSuccessAt"`
	FetchedAt     string `json:"fetchedAt"`
}

type syncState struct {
	LastRunAt         string                  `json:"lastRunAt,omitempty"`
	LastSuccessAt     *string                 `json:"lastSuccessAt"`
	LastFullSuccessAt *string                 `json:"lastFullSuccessAt"`
	GitHub            githubStatus            `json:"github"`
	Warnings          []string                `json:"warnings"`
	TranslationQueue  []queueEntry            `json:"translationQueue"`
	Projects          map[string]projectState `json:"projects"`
}

type githubStatus struct {
	Authenticated   bool `json:"authenticated"`
	LimitPerHour    int  `json:"limitPerHour"`
	MayBeIncomplete bool `json:"mayBeIncomplete"`
}

type Options struct {
	Root   string
	Only   []string
	Force  bool
	Token  string
	MaxAge time.Duration
	client *http.Client
}

type Summary struct{ OK, Missing, Failed, Pending, Updated int }

func readConfig(root string) (projectConfig, error) {
	var config projectConfig
	data, err := os.ReadFile(filepath.Join(root, "content", "config", "projects.json"))
	if err != nil {
		return config, err
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return config, err
	}
	if config.Version != 1 || len(config.Projects) == 0 {
		return config, errors.New("unsupported or empty project configuration")
	}
	slugs := make(map[string]bool)
	for _, project := range config.Projects {
		key := slug(project.Name)
		if key == "" || slugs[key] || !repositoryPattern.MatchString(project.Repository) {
			return config, fmt.Errorf("invalid or duplicate project %q", project.Name)
		}
		slugs[key] = true
	}
	return config, nil
}

func filterProjects(projects []project, names []string) ([]project, error) {
	if len(names) == 0 {
		return projects, nil
	}
	selected := make(map[string]bool)
	for _, name := range names {
		found := false
		for _, project := range projects {
			if strings.EqualFold(name, project.Name) || slices.ContainsFunc(project.Aliases, func(alias string) bool {
				return strings.EqualFold(alias, name)
			}) {
				selected[project.Name] = true
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown project %q", name)
		}
	}
	return slices.DeleteFunc(slices.Clone(projects), func(project project) bool { return !selected[project.Name] }), nil
}

func Sync(ctx context.Context, options Options, log io.Writer) (Summary, error) {
	config, err := readConfig(options.Root)
	if err != nil {
		return Summary{}, err
	}
	selected, err := filterProjects(config.Projects, options.Only)
	if err != nil {
		return Summary{}, err
	}
	if options.MaxAge <= 0 {
		options.MaxAge = 24 * time.Hour
	}
	directory := filepath.Join(options.Root, filepath.FromSlash(generatedPath))
	if err := os.MkdirAll(directory, 0755); err != nil {
		return Summary{}, err
	}
	lock, err := os.OpenFile(filepath.Join(directory, ".sync.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return Summary{}, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return Summary{}, fmt.Errorf("reference sync lock: %w", err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	var state syncState
	statePath := filepath.Join(directory, ".sync-state.json")
	if data, err := os.ReadFile(statePath); err == nil {
		if err := json.Unmarshal(data, &state); err != nil {
			return Summary{}, fmt.Errorf("read existing sync state: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Summary{}, err
	}
	if state.Projects == nil {
		state.Projects = make(map[string]projectState)
	}
	now := time.Now().UTC()
	timestamp := now.Format(time.RFC3339Nano)
	running := filepath.Join(directory, ".sync-running.json")
	projectNames := make([]string, len(selected))
	for index, project := range selected {
		projectNames[index] = project.Name
	}
	if err := atomicJSON(running, map[string]any{"startedAt": timestamp, "pid": os.Getpid(), "projects": projectNames}); err != nil {
		return Summary{}, err
	}
	client := options.client
	if client == nil {
		client = &http.Client{
			Timeout: 18 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	source := github{client, options.Token}
	var tasks sync.WaitGroup
	slots := make(chan struct{}, 3)
	results := make([]syncResult, len(selected))
	for i, project := range selected {
		prior := state.Projects[project.Name]
		tasks.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
				results[i] = syncProject(ctx, source, directory, project, prior, now, options)
			case <-ctx.Done():
			}
		})
	}
	tasks.Wait()
	if err := ctx.Err(); err != nil {
		return Summary{}, err
	}
	summary := Summary{}
	written := 0
	for i, project := range selected {
		result := results[i]
		state.Projects[project.Name] = result.state
		written += result.written
		for _, topic := range topics {
			if item := result.state.Topics[topic]; item.Status == "failed" {
				summary.Failed++
				fmt.Fprintf(log, "failed %s/%s: %s\n", project.Name, topic, item.Reason)
			}
		}
		fmt.Fprintf(log, "%s %s (%d updated)\n", result.state.Status, project.Name, result.written)
	}
	state.LastRunAt = timestamp
	if written > 0 {
		state.LastSuccessAt = &timestamp
	}
	if summary.Failed == 0 && len(selected) == len(config.Projects) {
		state.LastFullSuccessAt = &timestamp
	}
	state.GitHub = githubStatus{Authenticated: options.Token != "", LimitPerHour: 5000}
	state.Warnings = []string{}
	if options.Token == "" {
		state.GitHub.LimitPerHour = 60
		state.GitHub.MayBeIncomplete = true
		state.Warnings = append(state.Warnings, "GitHub 未认证：API 配额 60 次/小时，可能不完整")
		fmt.Fprintln(log, state.Warnings[0])
	}
	state.TranslationQueue = []queueEntry{}
	for _, project := range config.Projects {
		for _, topic := range topics {
			item := state.Projects[project.Name].Topics[topic]
			switch item.Status {
			case "ok":
				summary.OK++
			case "missing":
				summary.Missing++
			}
			if item.ContentStatus == "needs-translation" && item.File != "" {
				state.TranslationQueue = append(state.TranslationQueue, queueEntry{
					Project: project.Name, Topic: topic, File: item.File, SourceURL: item.SourceURL,
					LastSuccessAt: item.LastSuccessAt, FetchedAt: item.LastSuccessAt,
				})
			}
		}
	}
	summary.Pending = len(state.TranslationQueue)
	summary.Updated = written
	if err := atomicFile(filepath.Join(directory, "_translation-queue.md"), translationQueue(state.TranslationQueue, timestamp)); err != nil {
		return summary, err
	}
	if err := atomicJSON(statePath, state); err != nil {
		return summary, err
	}
	if err := os.Remove(running); err != nil {
		return summary, err
	}
	return summary, nil
}

func atomicJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return atomicFile(path, append(data, '\n'))
}

type syncResult struct {
	state   projectState
	written int
}

func syncProject(ctx context.Context, github github, directory string, project project, prior projectState, now time.Time, options Options) syncResult {
	timestamp := now.Format(time.RFC3339Nano)
	state := projectState{LastAttemptAt: timestamp, LastSuccessAt: prior.LastSuccessAt, Topics: make(map[string]topicState), Missing: []string{}, Warnings: []string{}}
	result := syncResult{state: state}
	var refresh []string
	for _, topic := range topics {
		base := slug(project.Name) + "." + topic
		old := prior.Topics[topic]
		if canonical, ok := translatedShard(directory, base, old, timestamp); ok {
			state.Topics[topic] = canonical
		} else if successful, err := time.Parse(time.RFC3339Nano, old.LastSuccessAt); !options.Force && err == nil &&
			old.Status == "ok" && now.Sub(successful) < options.MaxAge && regularFile(filepath.Join(directory, base+".md")) {
			state.Topics[topic] = old
		} else {
			refresh = append(refresh, topic)
		}
	}
	failed := 0
	if len(refresh) > 0 {
		metadata, endpoint, paths, err := github.details(ctx, project.Repository)
		for _, topic := range refresh {
			if err != nil {
				state.Topics[topic] = failedTopic(prior.Topics[topic], timestamp, err)
				failed++
				continue
			}
			state.Topics[topic] = refreshTopic(ctx, github, directory, project, metadata, endpoint, topic, paths, prior.Topics[topic], timestamp)
			switch state.Topics[topic].Status {
			case "ok":
				result.written++
			case "missing":
				state.Missing = append(state.Missing, topic)
			case "failed":
				failed++
			}
		}
	}
	if result.written > 0 {
		state.LastSuccessAt = timestamp
	}
	state.Status = "ok"
	if failed > 0 {
		state.Status = "partial"
		if failed == len(topics) {
			state.Status = "failed"
		}
	}
	result.state = state
	return result
}

func refreshTopic(ctx context.Context, github github, directory string, project project, metadata repository, endpoint, topic string, paths []string, prior topicState, timestamp string) topicState {
	selected := selectFiles(topic, paths)
	var files []sourceFile
	for _, file := range selected {
		source, err := github.text(ctx, endpoint, metadata.DefaultBranch, file)
		if err != nil {
			return failedTopic(prior, timestamp, err)
		}
		files = append(files, sourceFile{file, source})
	}
	if len(files) == 0 {
		if topic == "readme" {
			return failedTopic(prior, timestamp, errors.New("no README found"))
		}
		return missingTopic(prior, timestamp, "no "+topic+" files in repository")
	}
	document, state, err := contents(project, metadata, topic, files, timestamp)
	if err != nil {
		if topic == "stack" {
			return missingTopic(prior, timestamp, err.Error())
		}
		return failedTopic(prior, timestamp, err)
	}
	name := slug(project.Name) + "." + topic + ".md"
	if err := atomicFile(filepath.Join(directory, name), []byte(document)); err != nil {
		return failedTopic(prior, timestamp, err)
	}
	state.File = generatedPath + "/" + name
	return state
}

func failedTopic(prior topicState, at string, err error) topicState {
	prior.Status, prior.LastAttemptAt, prior.Reason = "failed", at, err.Error()
	return prior
}

func missingTopic(prior topicState, at, reason string) topicState {
	prior.Status, prior.LastAttemptAt, prior.Reason = "missing", at, reason
	return prior
}

func translatedShard(directory, base string, previous topicState, at string) (topicState, bool) {
	name := base + ".en.md"
	data, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil || len(data) == 0 {
		return topicState{}, false
	}
	metadata, _, ok := splitFrontmatter(string(data))
	if !ok || metadataValue(metadata, "lang") != "en" || metadataValue(metadata, "status") != "canonical" {
		return topicState{}, false
	}
	source := base + ".md"
	if raw, err := os.ReadFile(filepath.Join(directory, source)); err == nil {
		if header, body, ok := splitFrontmatter(string(raw)); ok && metadataValue(header, "lang") == "zh" {
			lines := []string{}
			for line := range strings.SplitSeq(header, "\n") {
				if !strings.HasPrefix(line, "status:") && !strings.HasPrefix(line, "canonical:") {
					lines = append(lines, line)
				}
			}
			lines = append(lines, "status: superseded", "canonical: "+name)
			canonical := "---\n" + strings.Join(lines, "\n") + "\n---\n" + body
			if string(raw) != canonical {
				if err := atomicFile(filepath.Join(directory, source), []byte(canonical)); err != nil {
					return failedTopic(previous, at, err), true
				}
			}
			previous.SourceShard = &sourceShard{generatedPath + "/" + source, "zh", "superseded"}
		}
	}
	previous.Status, previous.LastAttemptAt, previous.Reason = "ok", at, ""
	if previous.LastSuccessAt == "" {
		previous.LastSuccessAt = at
	}
	previous.File, previous.Bytes = generatedPath+"/"+name, len(data)
	previous.Language, previous.ContentStatus = "en", "canonical"
	if url := metadataValue(metadata, "url"); url != "" {
		previous.SourceURL = url
	}
	return previous, true
}

func regularFile(path string) bool {
	entry, err := os.Stat(path)
	return err == nil && entry.Mode().IsRegular()
}

func splitFrontmatter(raw string) (string, string, bool) {
	stripped, ok := strings.CutPrefix(raw, "---\n")
	if !ok {
		return "", raw, false
	}
	return strings.Cut(stripped, "\n---\n")
}

func metadataValue(block, key string) string {
	for line := range strings.SplitSeq(block, "\n") {
		if value, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return ""
}

func translationQueue(entries []queueEntry, fetchedAt string) []byte {
	var out strings.Builder
	fmt.Fprintf(&out, "---\ntitle: Reference translation queue\nsummary: Generated shards whose source is Chinese and whose status is needs-translation.\ntags: translation, queue, generated\nlang: en\nstatus: index\nfetchedAt: %s\n---\n\n# Reference translation queue\n\n> Pending shards: %d\n\n", fetchedAt, len(entries))
	if len(entries) == 0 {
		out.WriteString("None pending. Every Chinese shard has an English canonical.\n")
		return []byte(out.String())
	}
	out.WriteString("| Project | Topic | File | Source | Fetched at |\n| --- | --- | --- | --- | --- |\n")
	for _, item := range entries {
		fmt.Fprintf(&out, "| %s | %s | %s | %s | %s |\n", item.Project, item.Topic, item.File, item.SourceURL, item.FetchedAt)
	}
	return []byte(out.String())
}
