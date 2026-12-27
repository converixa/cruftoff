package project

import (
	"encoding/xml"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	flutterSDK    = regexp.MustCompile(`(?m)^\s+sdk:\s*["']?flutter\b`)
	makeClean     = regexp.MustCompile(`(?m)^clean\s*::?([^=]|$)`)
	dotnetProject = regexp.MustCompile(`(?i)[^"\\/<>|]+\.(cs|fs|vb)proj`)
	cargoSpace    = regexp.MustCompile(`(?m)^\s*\[workspace[.\]]`)
	cargoExclude  = regexp.MustCompile(`(?ms)^\s*exclude\s*=\s*\[(.*?)\]`)
	quoted        = regexp.MustCompile(`"([^"]+)"|'([^']+)'`)
)

func readText(elem ...string) string {
	b, err := os.ReadFile(filepath.Join(elem...))
	if err != nil {
		return ""
	}
	return string(b)
}

// detect returns the projects whose root is dir, judged only by marker files.
func detect(dir string, entries []fs.DirEntry) []*Project {
	files := map[string]bool{}
	var solutions, projFiles []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		files[name] = true
		switch strings.ToLower(filepath.Ext(name)) {
		case ".sln", ".slnx":
			// Native C++ solutions are not something dotnet can clean.
			if dotnetProject.MatchString(readText(dir, name)) {
				solutions = append(solutions, name)
			}
		case ".csproj", ".fsproj", ".vbproj":
			projFiles = append(projFiles, name)
		}
	}
	has := func(names ...string) bool {
		for _, n := range names {
			if files[n] {
				return true
			}
		}
		return false
	}

	var out []*Project
	add := func(k Kind) *Project {
		p := &Project{Dir: dir, Kind: k}
		out = append(out, p)
		return p
	}
	if has("pom.xml") {
		add(Maven)
	}
	if has("build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts") {
		add(Gradle)
	}
	if has("go.mod") {
		add(Go)
	}
	if has("Cargo.toml") {
		add(Cargo)
	}
	if has("Package.swift") {
		add(Swift)
	}
	if len(solutions) > 0 {
		add(Dotnet).files = solutions
	} else if len(projFiles) > 0 {
		add(Dotnet).files = projFiles
	}
	if has("pubspec.yaml") {
		if flutterSDK.MatchString(readText(dir, "pubspec.yaml")) {
			add(Flutter)
		} else {
			add(Dart)
		}
	}
	if has("pyproject.toml", "setup.py", "setup.cfg", "requirements.txt", "Pipfile") {
		add(Python)
	}
	if has("package.json") {
		add(Node)
	}
	if has("CMakeLists.txt") {
		add(CMake)
	} else if len(out) == 0 {
		// Makefiles appear in every ecosystem, so one only counts as a C/C++
		// project beside C/C++ sources and with a clean target.
		for _, m := range []string{"GNUmakefile", "makefile", "Makefile"} {
			if files[m] {
				if makeClean.MatchString(readText(dir, m)) && hasCSources(dir, entries) {
					add(Make)
				}
				break
			}
		}
	}
	return out
}

func hasCSources(dir string, entries []fs.DirEntry) bool {
	check := func(es []fs.DirEntry) bool {
		for _, e := range es {
			switch filepath.Ext(e.Name()) {
			case ".c", ".cc", ".cpp", ".cxx", ".C":
				if !e.IsDir() {
					return true
				}
			}
		}
		return false
	}
	if check(entries) {
		return true
	}
	src, _ := os.ReadDir(filepath.Join(dir, "src"))
	return check(src)
}

// mavenModules returns the folders a pom always builds. Modules that only
// appear in a profile are left out, since a plain "mvn clean" skips them.
func mavenModules(dir string) []string {
	var pom struct {
		Modules     []string `xml:"modules>module"`
		Subprojects []string `xml:"subprojects>subproject"`
	}
	b, err := os.ReadFile(filepath.Join(dir, "pom.xml"))
	if err != nil {
		return nil
	}
	dec := xml.NewDecoder(strings.NewReader(string(b)))
	dec.Strict = false
	// Module paths are ASCII in practice, so other encodings pass through.
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if dec.Decode(&pom) != nil {
		return nil
	}
	var out []string
	for _, m := range append(pom.Modules, pom.Subprojects...) {
		p := filepath.Join(dir, filepath.FromSlash(strings.TrimSpace(m)))
		if strings.EqualFold(filepath.Ext(p), ".xml") {
			p = filepath.Dir(p)
		}
		out = append(out, p)
	}
	return out
}

func hasGradleSettings(dir string) bool {
	for _, n := range []string{"settings.gradle", "settings.gradle.kts"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return true
		}
	}
	return false
}

// cargoWorkspace reports whether dir is a workspace root and what it excludes.
func cargoWorkspace(dir string) (bool, []string) {
	text := readText(dir, "Cargo.toml")
	if !cargoSpace.MatchString(text) {
		return false, nil
	}
	var excluded []string
	for _, block := range cargoExclude.FindAllStringSubmatch(text, -1) {
		for _, m := range quoted.FindAllStringSubmatch(block[1], -1) {
			excluded = append(excluded, filepath.Join(dir, filepath.FromSlash(m[1]+m[2])))
		}
	}
	return true, excluded
}

// isToolSource reports whether dir holds this tool's own source code.
func isToolSource(dir string) bool {
	for _, line := range strings.Split(readText(dir, "go.mod"), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "module" {
			return strings.Trim(f[1], `"`) == ToolModule
		}
	}
	return false
}
