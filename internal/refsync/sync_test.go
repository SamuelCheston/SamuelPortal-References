package refsync

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (send testTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return send(request)
}

func TestSyncKeepsCanonicalAndLastSuccessfulShard(t *testing.T) {
	root := t.TempDir()
	config := `{"version":1,"projects":[{"name":"Portal","displayName":"Portal","repository":"https://github.com/example/portal"}]}`
	if err := atomicFile(filepath.Join(root, "content", "config", "projects.json"), []byte(config)); err != nil {
		t.Fatal(err)
	}
	readme := "Portal documents author's public projects. The React interface lets visitors ask about those projects and read answers from local reference material."
	original := "# 入门\n\n这个项目提供资料同步功能、中文界面以及用于阅读文档的搜索入口。同步工作会保留历史资料和人工维护的英文版本。"
	doc := "content/references/generated/portal.docs"
	if err := atomicFile(filepath.Join(root, doc+".md"), []byte("---\nlang: zh\nstatus: needs-translation\n---\n"+original)); err != nil {
		t.Fatal(err)
	}
	if err := atomicFile(filepath.Join(root, doc+".en.md"), []byte("---\nlang: en\nstatus: canonical\n---\n# Hand translated\n")); err != nil {
		t.Fatal(err)
	}
	failedReadme := false
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("unexpected GitHub destination or credential")
		}
		status, response := 200, ""
		switch r.URL.Path {
		case "/repos/example/portal":
			response = `{"default_branch":"main","description":"Portal description","topics":["go"]}`
		case "/repos/example/portal/git/trees/main":
			response = `{"tree":[{"path":"README.md","type":"blob"},{"path":"go.mod","type":"blob"},{"path":"docs/README.md","type":"blob"}]}`
		case "/repos/example/portal/contents/README.md":
			if failedReadme {
				status = 404
				break
			}
			response = fileResponse(t, readme)
		case "/repos/example/portal/contents/go.mod":
			response = fileResponse(t, "module example.test/portal\n\ngo 1.26\n\nrequire github.com/gin-gonic/gin v1.10.0\n")
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			status = 404
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	options := Options{Root: root, Force: true, Token: "fixture", client: client}
	result, err := Sync(context.Background(), options, io.Discard)
	if err != nil || result.Failed != 0 || result.OK != 4 || result.Pending != 0 {
		t.Fatalf("sync result %#v, %v", result, err)
	}
	superseded := read(t, filepath.Join(root, doc+".md"))
	if !strings.Contains(superseded, "status: superseded\ncanonical: portal.docs.en.md") || !strings.HasSuffix(superseded, original) {
		t.Fatalf("translated shard was not preserved: %s", superseded)
	}
	if actual := read(t, filepath.Join(root, doc+".en.md")); !strings.HasSuffix(actual, "# Hand translated\n") {
		t.Fatalf("canonical text was overwritten: %s", actual)
	}
	stack := read(t, filepath.Join(root, "content/references/generated/portal.stack.md"))
	if !strings.Contains(stack, "Frameworks: Gin (from go.mod)") || !strings.Contains(stack, "Runtime: Go 1.26 (from go.mod)") {
		t.Fatalf("unproven or missing stack facts: %s", stack)
	}
	statePath := filepath.Join(root, "content/references/generated/.sync-state.json")
	var before, after syncState
	if err := json.Unmarshal([]byte(read(t, statePath)), &before); err != nil {
		t.Fatal(err)
	}
	failedReadme = true
	result, err = Sync(context.Background(), options, io.Discard)
	if err != nil || result.Failed != 1 {
		t.Fatalf("partial failure summary %#v, %v", result, err)
	}
	if err := json.Unmarshal([]byte(read(t, statePath)), &after); err != nil {
		t.Fatal(err)
	}
	if after.LastFullSuccessAt == nil || before.LastFullSuccessAt == nil || *after.LastFullSuccessAt != *before.LastFullSuccessAt {
		t.Fatal("partial failure overwrote last full success")
	}
	if !strings.Contains(read(t, filepath.Join(root, "content/references/generated/portal.readme.md")), readme) {
		t.Fatal("failed refresh overwrote the last successful README")
	}
}

func TestPackIsReproducibleAndPreventsOverwrite(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{
		"content/config/projects.json":                    "{}",
		"content/references/project.en.md":                "English reference",
		"content/references/generated/source.en.md":       "English translation",
		"content/references/generated/source.md":          "Generated source",
		"content/references/generated/.sync-state.json":   "{}",
		"content/references/generated/.sync-running.json": "{}",
	} {
		if err := atomicFile(filepath.Join(root, name), []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	one, two := filepath.Join(t.TempDir(), "one"), filepath.Join(t.TempDir(), "two")
	first, err := Pack(root, one, false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Pack(root, two, false)
	if err != nil || first.ContentVersion != second.ContentVersion || len(first.Files) != 5 {
		t.Fatalf("pack identity mismatch: %#v %#v %v", first, second, err)
	}
	if _, err := Pack(root, one, false); err == nil {
		t.Fatal("pack overwrote the same destination")
	}
	example, err := Pack(root, filepath.Join(t.TempDir(), "canonical"), true)
	if err != nil || len(example.Files) != 3 {
		t.Fatalf("canonical pack %#v, %v", example, err)
	}
	if slices.ContainsFunc(first.Files, func(file Artifact) bool { return strings.HasSuffix(file.Path, ".sync-running.json") }) {
		t.Fatal("interrupted sync marker was included")
	}
}

func TestManifestFactsUseOnlyDeclaredSources(t *testing.T) {
	for _, fixture := range []struct{ file, source, expected string }{
		{"package.json", `{"dependencies":{"react":"^19"},"engines":{"node":">=24"}}`, "Frameworks: React (from package.json)"},
		{"Cargo.toml", "[package]\nedition = \"2024\"\n[dependencies]\naxum = \"0.8\"\n", "Frameworks: Axum (from Cargo.toml)"},
		{"pyproject.toml", "[project]\nrequires-python = \">=3.12\"\ndependencies = [\"fastapi>=1\"]", "Frameworks: FastAPI (from pyproject.toml)"},
		{"Dockerfile", "ARG NODE=24\nFROM node:${NODE}\n", "Runtime: image node:24 (from Dockerfile)"},
		{"app.csproj", `<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup><TargetFramework>net10.0</TargetFramework></PropertyGroup></Project>`, "Frameworks: ASP.NET Core (from app.csproj)"},
	} {
		t.Run(fixture.file, func(t *testing.T) {
			actual, err := manifestFacts(fixture.file, fixture.source)
			if err != nil || !strings.Contains(actual, fixture.expected) {
				t.Fatalf("%v: %s", err, actual)
			}
		})
	}
	for _, file := range []string{"package.json", "go.mod", "pyproject.toml", "app.csproj"} {
		if _, err := manifestFacts(file, "\x00{} some random fragment"); err == nil {
			t.Errorf("%s accepted a malformed declaration", file)
		}
	}
	if files := selectFiles("stack", []string{"vendor/pkg/go.mod", "tools/examples/go.mod", "go.mod", "ui/package.json"}); !slices.Equal(files, []string{"go.mod", "ui/package.json"}) {
		t.Fatalf("unexpected stack manifests: %v", files)
	}
}

func fileResponse(t *testing.T, content string) string {
	t.Helper()
	response, err := json.Marshal(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(content))})
	if err != nil {
		t.Fatal(err)
	}
	return string(response)
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(bytes.Clone(raw))
}

func TestPublishPackUsesVersionedImmutableDirectories(t *testing.T) {
	root, destination := t.TempDir(), t.TempDir()
	if err := atomicFile(filepath.Join(root, "content/config/projects.json"), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	document := filepath.Join(root, "content/references/topic.en.md")
	if err := atomicFile(document, []byte("first version")); err != nil {
		t.Fatal(err)
	}
	first, err := PublishPack(root, destination)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicFile(document, []byte("second version")); err != nil {
		t.Fatal(err)
	}
	second, err := PublishPack(root, destination)
	if err != nil {
		t.Fatal(err)
	}
	if first.ContentVersion == second.ContentVersion {
		t.Fatal("changed content did not produce a new pack")
	}
	if link, err := os.Readlink(filepath.Join(destination, "latest")); err != nil || link != second.ContentVersion {
		t.Fatalf("incorrect published symlink %s, %v", link, err)
	}
	if got := read(t, filepath.Join(destination, first.ContentVersion, "content/references/topic.en.md")); got != "first version" {
		t.Fatalf("previous version changed: %q", got)
	}
}
