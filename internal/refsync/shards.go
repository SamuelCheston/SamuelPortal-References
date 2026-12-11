package refsync

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var topics = []string{"readme", "docs", "build", "license", "api", "stack"}

type topicPolicy struct {
	title string
	files int
	chars int
}

var topicPolicies = map[string]topicPolicy{
	"readme": {"README", 1, 60000}, "docs": {"documentation", 8, 48000},
	"build": {"build manifest", 3, 24000}, "license": {"license", 1, 24000},
	"api": {"API and contract documentation", 6, 48000}, "stack": {"technology stack", 8, 24000},
}

var readmeNames = strings.Fields("README.md readme.md README.MD Readme.md README.rst README.txt README")
var manifests = strings.Fields("package.json go.mod Cargo.toml pyproject.toml pom.xml build.gradle build.gradle.kts composer.json Makefile CMakeLists.txt")
var stackPriority = strings.Fields("package.json go.mod cargo.toml pyproject.toml composer.json requirements.txt pom.xml build.gradle build.gradle.kts cmakelists.txt makefile dockerfile containerfile")
var licenseNames = strings.Fields("LICENSE LICENSE.md LICENSE.txt COPYING COPYING.md")
var docsNames = strings.Fields("docs/README.md docs/index.md docs/index.mdx doc/README.md documentation/README.md")
var apiNames = strings.Fields("openapi.yaml openapi.yml openapi.json swagger.yaml swagger.yml swagger.json api.md API.md docs/api.md docs/api/README.md docs/contract.md contracts/README.md knowledge/README.md")
var textFile = regexp.MustCompile(`(?i)\.(?:md|mdx|rst|txt|adoc)$`)
var stackManifest = regexp.MustCompile(`(?i)^(?:package\.json|go\.mod|cargo\.toml|pyproject\.toml|composer\.json|requirements(?:[-_.][a-z0-9_.-]+)?\.txt|pom\.xml|build\.gradle(?:\.kts)?|cmakelists\.txt|[a-z0-9_.-]+\.csproj|(?:docker|container)file(?:\.[a-z0-9_.-]+)?|makefile)$`)
var vendorPath = regexp.MustCompile(`(?i)(?:^|/)(?:node_modules|vendor|third_party|third-party|dist|build|target|\.git|\.next|coverage|examples?|testdata|fixtures?|samples?)/`)
var licenseFile = regexp.MustCompile(`(?i)^(?:licen[cs]e|copying)(?:\.[a-z0-9]+)?$`)
var docsPrefix = regexp.MustCompile(`(?i)^(?:docs?|documentation)/`)
var apiPath = regexp.MustCompile(`(?i)(?:^|/)(?:openapi|swagger|asyncapi)(?:[._-][^/]*)?\.(?:ya?ml|json)$|(?:^|/)(?:api|apis|contract|contracts|adr|adrs|knowledge)(?:/|$)|(?:^|/)(?:api|contract|contracts)\.(?:md|mdx|ya?ml|json)$`)
var noiseFile = regexp.MustCompile(`(?i)^(?:contributing|changelog|changes|code_of_conduct|security|support)(?:\.|$)`)
var excludedSection = regexp.MustCompile(`(?i)^(?:contribut(?:ing|ors?)|license|licence|acknowledg(?:e)?ments?|code of conduct|security(?: policy)?)\b`)
var badgeHost = regexp.MustCompile(`(?i)shields\.io|badge\.fury|badgen\.net|badge\.svg|travis-ci\.(?:org|com)|circleci\.com|codecov\.io|coveralls\.io|codeclimate\.com|sonarcloud\.io|snyk\.io|/actions/workflows/|github\.com/[^/\s]+/[^/\s]+/actions`)
var nonEnglishReadme = regexp.MustCompile(`(?i)\.(?:zh|ja|ko|ru|fr|de|es|pt|tr|it|pl|vi)(?:[-_.]|$)`)
var heading = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)
var badgeLink = regexp.MustCompile(`\[!\[[^\]]*\]\([^)]*\)\]\([^)]*\)|!\[[^\]]*\]\([^)]*\)`)
var bareMarkup = regexp.MustCompile(`(?s)<[^>]+>|\[([^\]]+)\]\([^)]+\)|https?://[^\s]+|\x60[^\x60]+\x60`)
var slugSeparator = regexp.MustCompile(`[^a-z0-9]+`)
var releaseDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

func selectFiles(topic string, paths []string) []string {
	var priority []string
	if topic == "readme" {
		priority = readmeNames
	}
	if topic == "docs" {
		priority = docsNames
	}
	if topic == "api" {
		priority = apiNames
	}
	if topic == "build" {
		priority = manifests
	}
	if topic == "license" {
		priority = licenseNames
	}
	result := []string{}
	for _, file := range paths {
		base := path.Base(file)
		if vendorPath.MatchString(file) || noiseFile.MatchString(base) {
			continue
		}
		switch topic {
		case "readme":
			if !strings.Contains(file, "/") && strings.HasPrefix(strings.ToLower(base), "readme") && !nonEnglishReadme.MatchString(base) {
				result = append(result, file)
			}
		case "docs":
			if docsPrefix.MatchString(file) && textFile.MatchString(file) {
				result = append(result, file)
			}
		case "api":
			if slices.Contains(priority, file) || apiPath.MatchString(file) &&
				(textFile.MatchString(file) || strings.HasSuffix(file, ".json") || strings.HasSuffix(file, ".yml") || strings.HasSuffix(file, ".yaml")) {
				result = append(result, file)
			}
		case "license":
			if licenseFile.MatchString(base) {
				result = append(result, file)
			}
		case "build":
			if slices.Contains(manifests, base) {
				result = append(result, file)
			}
		case "stack":
			if stackManifest.MatchString(base) {
				result = append(result, file)
			}
		}
	}
	order := func(name string, values []string) int {
		index := slices.Index(values, name)
		if index < 0 {
			return len(values)
		}
		return index
	}
	slices.SortStableFunc(result, func(left, right string) int {
		if topic == "stack" {
			return cmp.Or(cmp.Compare(strings.Count(left, "/"), strings.Count(right, "/")),
				cmp.Compare(order(strings.ToLower(path.Base(left)), stackPriority), order(strings.ToLower(path.Base(right)), stackPriority)),
				strings.Compare(left, right))
		}
		return cmp.Or(cmp.Compare(order(left, priority), order(right, priority)),
			cmp.Compare(strings.Count(left, "/"), strings.Count(right, "/")), strings.Compare(left, right))
	})
	return result[:min(len(result), topicPolicies[topic].files)]
}

func cleanProse(text string) string {
	var out []string
	ignored, fenced := 0, false
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	for line := range strings.SplitSeq(text, "\n") {
		if match := heading.FindStringSubmatch(line); !fenced && match != nil {
			level := len(match[1])
			if ignored > 0 && level <= ignored {
				ignored = 0
			}
			if excludedSection.MatchString(strings.TrimSpace(match[2])) {
				if ignored == 0 {
					ignored = level
				}
				continue
			}
		}
		if ignored != 0 {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "```") || strings.HasPrefix(strings.TrimSpace(line), "~~~") {
			fenced = !fenced
		}
		if !fenced {
			line = badgeLink.ReplaceAllStringFunc(line, func(link string) string {
				if badgeHost.MatchString(link) {
					return ""
				}
				return link
			})
			if strings.TrimSpace(line) == "" && len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
				continue
			}
		}
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func textLanguage(body string) string {
	cjk, latin := 0, 0
	for _, char := range bareMarkup.ReplaceAllString(body, "$1") {
		if unicode.Is(unicode.Han, char) {
			cjk++
		}
		if unicode.Is(unicode.Latin, char) {
			latin++
		}
	}
	if cjk >= 8 && cjk*3 > latin {
		return "zh"
	}
	return "en"
}

func boundary(text string, limit int) (string, bool) {
	runes := []rune(text)
	if len(runes) <= limit {
		return strings.TrimSpace(text), false
	}
	prefix := string(runes[:limit])
	for _, separator := range []string{"\n\n", "\n", "。", "！", "？", ". ", " "} {
		index := strings.LastIndex(prefix, separator)
		if index > len(prefix)*3/5 {
			return strings.TrimSpace(prefix[:index+len(separator)]), true
		}
	}
	return strings.TrimSpace(prefix), true
}

type sourceFile struct{ path, text string }

func contents(project project, metadata repository, topic string, files []sourceFile, fetchedAt string) (string, topicState, error) {
	if len(files) == 0 {
		return "", topicState{}, errors.New("no repository files available")
	}
	policy := topicPolicies[topic]
	remaining := policy.chars
	var used []string
	var sections []string
	for _, file := range files {
		if remaining <= 0 {
			break
		}
		text := strings.TrimSpace(file.text)
		switch topic {
		case "readme", "docs", "api":
			text = cleanProse(text)
		case "stack":
			var err error
			text, err = manifestFacts(file.path, text)
			if err != nil {
				continue
			}
		}
		if text == "" {
			continue
		}
		body, cut := boundary(text, min(12000, remaining))
		if cut {
			body += "\n\n[truncated: this shard is capped by the per-file reference budget; the upstream document continues]"
		}
		remaining -= len([]rune(body))
		if topic != "readme" {
			body = fmt.Sprintf("## %s\n\nSource: %s\n\n%s", file.path, blobURL(project, metadata, file.path), body)
		}
		used = append(used, file.path)
		sections = append(sections, body)
	}
	body := strings.Join(sections, "\n\n")
	if len(used) == 0 || ((topic == "readme" || topic == "docs" || topic == "api") &&
		len([]rune(strings.Join(strings.Fields(bareMarkup.ReplaceAllString(body, "$1")), ""))) < 40) {
		return "", topicState{}, errors.New("no substantive source content")
	}
	language, status := textLanguage(body), "canonical"
	if topic == "stack" {
		language = "en"
	}
	if language == "zh" {
		status = "needs-translation"
	}
	title := plainLine(cmp.Or(project.DisplayName, project.Name) + " " + policy.title)
	url := blobURL(project, metadata, used[0])
	summary := plainLine(cmp.Or(metadata.Description, "No repository description."))
	tags := plainLine(cmp.Or(strings.Join(metadata.Topics, ", "), project.Name))
	if topic == "stack" {
		tags += ", tech-stack, stack"
	}
	published := cmp.Or(releaseDate.FindString(metadata.PushedAt), releaseDate.FindString(fetchedAt))
	repository := strings.TrimPrefix(project.Repository, "https://github.com/")
	front := fmt.Sprintf("---\ntitle: %s\nurl: %s\npublishedAt: %s\nsummary: %s\ntags: %s\nlang: %s\nstatus: %s\nsource: github\ntopic: %s\nrepo: %s\nbranch: %s\nfetchedAt: %s\n---\n",
		title, url, published, summary, tags, language, status, topic, repository, plainLine(metadata.DefaultBranch), fetchedAt)
	intro := fmt.Sprintf("# %s\n\n> Source: %s\n> Repository: %s\n> Branch: %s\n> Description: %s\n> Topics: %s\n> Last updated: %s\n> Fetched at: %s\n",
		title, url, repository, plainLine(metadata.DefaultBranch), summary, tags, published, fetchedAt)
	if topic == "stack" {
		intro += "> Evidence: extracted only from the listed manifest files; missing manifests are not inferred.\n"
	}
	result := front + intro + "\n" + body + "\n"
	return result, topicState{
		Status: "ok", LastAttemptAt: fetchedAt, LastSuccessAt: fetchedAt, SourceURL: url,
		Bytes: len(result), Sources: used, Language: language, ContentStatus: status,
	}, nil
}

func plainLine(value string) string { return strings.Join(strings.Fields(value), " ") }

func slug(name string) string {
	return strings.Trim(slugSeparator.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func blobURL(project project, repository repository, file string) string {
	return project.Repository + "/blob/" + url.PathEscape(repository.DefaultBranch) + "/" + githubPath(file)
}
