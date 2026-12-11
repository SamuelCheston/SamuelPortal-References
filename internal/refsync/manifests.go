package refsync

import (
	"cmp"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"golang.org/x/mod/modfile"
)

type facts struct {
	runtime      []string
	language     []string
	frameworks   []string
	dependencies []string
	tooling      []string
}

type dependency struct{ name, display string }

var leadingDependency = regexp.MustCompile(`^[A-Za-z0-9_.@/-]+`)
var dockerArg = regexp.MustCompile(`(?im)^ARG\s+([A-Za-z_][A-Za-z0-9_]*)(?:=(\S+))?`)
var dockerFrom = regexp.MustCompile(`(?im)^FROM\s+(?:--\S+\s+)*(\S+)`)
var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
var gradleDep = regexp.MustCompile(`(?m)^\s*(?:implementation|api|compileOnly|runtimeOnly|testImplementation|kapt)\s*[("']+([^"')]+)`)
var gradleKotlin = regexp.MustCompile(`(?i)kotlin\s*\(|org\.jetbrains\.kotlin`)
var gradleJava = regexp.MustCompile(`(?i)java|application|spring-boot`)
var cmakeLanguages = regexp.MustCompile(`(?i)enable_language\s*\(\s*([^)]+)\)|project\s*\([^)]*\bLANGUAGES\s+([^)]+)\)`)
var requirements = regexp.MustCompile(`^requirements(?:[-_.][a-z0-9_.-]+)?\.txt$`)

func classify(values []dependency, known []framework) (matches, other []string) {
	for _, value := range values {
		name := leadingDependency.FindString(value.name)
		found := false
		for _, framework := range known {
			if framework.pattern.MatchString(name) {
				matches = addUnique(matches, framework.name)
				found = true
				break
			}
		}
		if !found {
			other = addUnique(other, value.display)
		}
	}
	return
}

func addUnique(values []string, value string) []string {
	if value == "" || slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

func names(values map[string]string) []dependency {
	fields := slices.Sorted(maps.Keys(values))
	out := make([]dependency, 0, len(fields))
	for _, key := range fields {
		out = append(out, dependency{key, plainLine(key + " " + values[key])})
	}
	return out
}

func packageFacts(data string) (facts, error) {
	var manifest struct {
		Engines         struct{ Node string }
		PackageManager  string
		Dependencies    map[string]string
		DevDependencies map[string]string
	}
	if err := json.Unmarshal([]byte(data), &manifest); err != nil || !strings.HasPrefix(strings.TrimSpace(data), "{") {
		return facts{}, errors.New("package.json is not a valid object")
	}
	result := facts{language: []string{"JavaScript"}, tooling: []string{"npm scripts"}}
	if manifest.Engines.Node != "" {
		result.runtime = []string{"Node.js " + manifest.Engines.Node}
	}
	if _, production := manifest.Dependencies["typescript"]; production || manifest.DevDependencies["typescript"] != "" {
		result.language = []string{"TypeScript"}
	}
	result.frameworks, result.dependencies = classify(names(manifest.Dependencies), jsFrameworks)
	tooling, _ := classify(names(manifest.DevDependencies), jsTooling)
	result.tooling = append(result.tooling, tooling...)
	if manifest.PackageManager != "" {
		result.tooling = append([]string{manifest.PackageManager}, result.tooling...)
	}
	if len(manifest.Dependencies)+len(manifest.DevDependencies) == 0 {
		result.tooling = append(result.tooling, "npm")
	}
	return result, nil
}

func goFacts(filename, data string) (facts, error) {
	manifest, err := modfile.ParseLax(filename, []byte(data), nil)
	if err != nil || manifest.Module == nil {
		return facts{}, errors.New("invalid Go module declaration")
	}
	result := facts{language: []string{"Go"}, tooling: []string{"Go modules"}}
	if manifest.Go != nil {
		result.runtime = []string{"Go " + manifest.Go.Version}
	}
	var dependencies []dependency
	for _, requirement := range manifest.Require {
		if !requirement.Indirect {
			dependencies = append(dependencies, dependency{requirement.Mod.Path, requirement.Mod.Path + " " + requirement.Mod.Version})
		}
	}
	result.frameworks, result.dependencies = classify(dependencies, goFrameworks)
	return result, nil
}

func cargoFacts(data string) (facts, error) {
	type table struct {
		Dependencies      map[string]any `toml:"dependencies"`
		Development       map[string]any `toml:"dev-dependencies"`
		BuildDependencies map[string]any `toml:"build-dependencies"`
	}
	var manifest struct {
		table
		Package struct {
			Edition string `toml:"edition"`
			Version string `toml:"rust-version"`
		}
		Workspace table
		Target    map[string]table
	}
	if _, err := toml.Decode(data, &manifest); err != nil {
		return facts{}, err
	}
	result := facts{language: []string{"Rust"}, tooling: []string{"Cargo"}}
	if manifest.Package.Version != "" {
		result.runtime = append(result.runtime, "Rust "+manifest.Package.Version)
	}
	if manifest.Package.Edition != "" {
		result.runtime = append(result.runtime, "Rust edition "+manifest.Package.Edition)
	}
	tables := []table{manifest.table, manifest.Workspace}
	for _, target := range slices.Sorted(maps.Keys(manifest.Target)) {
		tables = append(tables, manifest.Target[target])
	}
	var dependencies []dependency
	for _, table := range tables {
		for _, entries := range []map[string]any{table.Dependencies, table.Development, table.BuildDependencies} {
			for _, key := range slices.Sorted(maps.Keys(entries)) {
				var version string
				switch entry := entries[key].(type) {
				case string:
					version = entry
				case map[string]any:
					version, _ = entry["version"].(string)
				}
				dependencies = append(dependencies, dependency{key, plainLine(key + " " + version)})
			}
		}
	}
	result.frameworks, result.dependencies = classify(dependencies, rustFrameworks)
	return result, nil
}

func pythonFacts(data string, project bool) (facts, error) {
	result := facts{language: []string{"Python"}}
	var dependencies, build []dependency
	appendSpecs := func(values []string) []dependency {
		var result []dependency
		for _, value := range values {
			if value = strings.TrimSpace(value); value != "" && !strings.HasPrefix(value, "#") &&
				!strings.HasPrefix(value, "-") && !strings.HasPrefix(value, "http") {
				result = append(result, dependency{value, value})
			}
		}
		return result
	}
	if project {
		var manifest struct {
			Project struct {
				RequiresPython string `toml:"requires-python"`
				Dependencies   []string
			}
			Build struct{ Requires []string } `toml:"build-system"`
			Tool  struct {
				Poetry struct{ Dependencies map[string]any }
			}
		}
		if _, err := toml.Decode(data, &manifest); err != nil {
			return facts{}, err
		}
		if manifest.Project.RequiresPython != "" {
			result.runtime = []string{"Python " + manifest.Project.RequiresPython}
		}
		dependencies = appendSpecs(manifest.Project.Dependencies)
		build = appendSpecs(manifest.Build.Requires)
		for _, name := range slices.Sorted(maps.Keys(manifest.Tool.Poetry.Dependencies)) {
			if !strings.EqualFold(name, "python") {
				dependencies = append(dependencies, dependency{name, name})
			}
		}
	} else {
		dependencies = appendSpecs(strings.Split(data, "\n"))
	}
	result.frameworks, result.dependencies = classify(append(dependencies, build...), pythonFrameworks)
	result.tooling, _ = classify(build, pythonTooling)
	if len(result.tooling) == 0 {
		result.tooling = []string{"pip"}
	}
	return result, nil
}

func xmlFacts(data string, csproj bool) (facts, error) {
	if csproj {
		var manifest struct {
			XMLName    xml.Name `xml:"Project"`
			SDK        string   `xml:"Sdk,attr"`
			Properties []struct {
				Framework  string `xml:"TargetFramework"`
				Frameworks string `xml:"TargetFrameworks"`
			} `xml:"PropertyGroup"`
			Packages []struct {
				Name           string `xml:"Include,attr"`
				Version        string `xml:"Version,attr"`
				VersionElement string `xml:"Version"`
			} `xml:"ItemGroup>PackageReference"`
		}
		if err := xml.Unmarshal([]byte(data), &manifest); err != nil {
			return facts{}, err
		}
		result := facts{language: []string{"C#"}, tooling: []string{"dotnet CLI"}}
		if manifest.SDK != "" {
			sdk := manifest.SDK
			if strings.Contains(sdk, "Web") {
				sdk = "ASP.NET Core"
			}
			result.frameworks = []string{sdk}
		}
		for _, property := range manifest.Properties {
			for value := range strings.SplitSeq(cmp.Or(property.Framework, property.Frameworks), ";") {
				if value = plainLine(value); value != "" {
					result.runtime = addUnique(result.runtime, ".NET "+value)
				}
			}
		}
		var dependencies []dependency
		for _, pkg := range manifest.Packages {
			dependencies = append(dependencies, dependency{pkg.Name, plainLine(pkg.Name + " " + cmp.Or(pkg.Version, pkg.VersionElement))})
		}
		detected, others := classify(dependencies, dotnetFrameworks)
		for _, framework := range detected {
			result.frameworks = addUnique(result.frameworks, framework)
		}
		result.dependencies = others
		return result, nil
	}
	var manifest struct {
		XMLName    xml.Name `xml:"project"`
		Properties struct {
			Java    string `xml:"java.version"`
			Source  string `xml:"maven.compiler.source"`
			Release string `xml:"maven.compiler.release"`
			Target  string `xml:"maven.compiler.target"`
		} `xml:"properties"`
		Dependencies []struct {
			Artifact string `xml:"artifactId"`
		} `xml:"dependencies>dependency"`
	}
	if err := xml.Unmarshal([]byte(data), &manifest); err != nil {
		return facts{}, err
	}
	result := facts{tooling: []string{"Maven"}}
	if version := cmp.Or(manifest.Properties.Java, manifest.Properties.Source, manifest.Properties.Release, manifest.Properties.Target); version != "" {
		result.runtime = []string{"Java " + plainLine(version)}
		result.language = []string{"Java"}
	} else if strings.Contains(data, "maven-compiler-plugin") {
		result.language = []string{"Java"}
	}
	if strings.Contains(data, "kotlin-maven-plugin") {
		result.language = append(result.language, "Kotlin")
	}
	for _, dep := range manifest.Dependencies {
		result.dependencies = addUnique(result.dependencies, plainLine(dep.Artifact))
	}
	return result, nil
}

func manifestFacts(filename, data string) (string, error) {
	base := strings.ToLower(path.Base(filename))
	var result facts
	var err error
	switch {
	case base == "package.json":
		result, err = packageFacts(data)
	case base == "go.mod":
		result, err = goFacts(filename, data)
	case base == "cargo.toml":
		result, err = cargoFacts(data)
	case base == "pyproject.toml" || requirements.MatchString(base):
		result, err = pythonFacts(data, base == "pyproject.toml")
	case base == "composer.json":
		var composer struct{ Require map[string]string }
		if err = json.Unmarshal([]byte(data), &composer); err == nil && strings.HasPrefix(strings.TrimSpace(data), "{") {
			result = facts{language: []string{"PHP"}, tooling: []string{"Composer"}}
			if version := composer.Require["php"]; version != "" {
				result.runtime = []string{"PHP " + version}
				delete(composer.Require, "php")
			}
			result.frameworks, result.dependencies = classify(names(composer.Require), phpFrameworks)
		} else if err == nil {
			err = errors.New("composer.json is not an object")
		}
	case base == "pom.xml" || strings.HasSuffix(base, ".csproj"):
		result, err = xmlFacts(data, base != "pom.xml")
	case base == "build.gradle" || base == "build.gradle.kts":
		result.tooling = []string{"Gradle"}
		if gradleKotlin.MatchString(data) {
			result.language = append(result.language, "Kotlin")
		}
		if gradleJava.MatchString(data) {
			result.language = append(result.language, "Java")
		}
		for _, match := range gradleDep.FindAllStringSubmatch(data, -1) {
			fields := strings.Split(match[1], ":")
			result.dependencies = addUnique(result.dependencies, strings.Join(fields[:min(len(fields), 2)], ":"))
		}
	case base == "cmakelists.txt":
		result.tooling = []string{"CMake"}
		if match := cmakeLanguages.FindStringSubmatch(data); match != nil {
			for _, language := range strings.Fields(cmp.Or(match[1], match[2])) {
				if strings.EqualFold(language, "CXX") {
					language = "C++"
				}
				result.language = addUnique(result.language, language)
			}
		}
	case base == "makefile":
		result.tooling = []string{"GNU Make"}
	case strings.HasPrefix(base, "dockerfile") || strings.HasPrefix(base, "containerfile"):
		result.tooling = []string{"Docker"}
		args := make(map[string]string)
		for _, item := range dockerArg.FindAllStringSubmatch(data, -1) {
			args[item[1]] = item[2]
		}
		for _, item := range dockerFrom.FindAllStringSubmatch(data, -1) {
			replacement := variable.ReplaceAllStringFunc(item[1], func(match string) string {
				return cmp.Or(args[strings.Trim(match, "${}")], match)
			})
			result.runtime = addUnique(result.runtime, "image "+replacement)
		}
		if len(result.runtime) == 0 {
			err = errors.New("Dockerfile has no FROM instruction")
		}
	default:
		err = errors.New("unsupported manifest")
	}
	if err != nil {
		return "", err
	}
	var summary []string
	for _, field := range []struct {
		label  string
		values []string
		max    int
	}{
		{"Runtime", result.runtime, 4}, {"Language", result.language, len(result.language)}, {"Frameworks", result.frameworks, 8},
		{"Key dependencies", result.dependencies, 12}, {"Build tooling", result.tooling, 6},
	} {
		summary = append(summary, fmt.Sprintf("- %s: %s (from %s)", field.label,
			cmp.Or(plainLine(strings.Join(field.values[:min(len(field.values), field.max)], ", ")), "not declared"), filename))
	}
	return strings.Join(summary, "\n"), nil
}
