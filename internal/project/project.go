// Package project discovers software projects and decides how each is cleaned.
package project

import (
	"path/filepath"
	"sort"
	"strings"
)

// ToolModule is the Go module path of this tool. A project declaring it is the
// tool's own source and is never cleaned.
const ToolModule = "github.com/converixa/lang-project-cleaner"

// Kind identifies the build system of a project.
type Kind string

const (
	Maven   Kind = "maven"
	Gradle  Kind = "gradle"
	Go      Kind = "go"
	Python  Kind = "python"
	Node    Kind = "node"
	Cargo   Kind = "cargo"
	Dotnet  Kind = "dotnet"
	Swift   Kind = "swift"
	CMake   Kind = "cmake"
	Make    Kind = "make"
	Flutter Kind = "flutter"
	Dart    Kind = "dart"
)

var languageOf = map[Kind]string{
	Maven: "java", Gradle: "java", Go: "go", Python: "python",
	Node: "javascript", Cargo: "rust", Dotnet: "csharp", Swift: "swift",
	CMake: "cpp", Make: "cpp", Flutter: "dart", Dart: "dart",
}

var aliases = map[string]string{
	"kotlin": "java", "golang": "go", "py": "python", "js": "javascript",
	"node": "javascript", "typescript": "javascript", "ts": "javascript",
	"c#": "csharp", "dotnet": "csharp", "c": "cpp", "c++": "cpp",
	"flutter": "dart",
}

// Languages returns every supported language name, sorted.
func Languages() []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range languageOf {
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out
}

// ParseLanguage resolves a language name or alias to its canonical name.
func ParseLanguage(s string) (string, bool) {
	s = strings.ToLower(s)
	if a, ok := aliases[s]; ok {
		return a, true
	}
	for _, l := range languageOf {
		if l == s {
			return l, true
		}
	}
	return "", false
}

// Command is one invocation of a language tool, run in the project folder.
type Command struct {
	Tool string
	Args []string
	Env  []string
}

func (c Command) String() string {
	return strings.Join(append([]string{c.Tool}, c.Args...), " ")
}

// Project is one discovered project.
type Project struct {
	Dir  string
	Kind Kind
	// Commands are the native clean commands. When empty, the project has no
	// native clean and known generated folders are deleted instead.
	Commands []Command
	// SkipReason is set when the project must not be cleaned.
	SkipReason string

	files []string // solution or project files (dotnet only)
}

// Language returns the canonical language name of the project.
func (p *Project) Language() string { return languageOf[p.Kind] }

// Action describes how the project is cleaned.
func (p *Project) Action() string {
	if len(p.Commands) == 0 {
		return "delete generated folders"
	}
	first := p.Commands[0]
	switch p.Kind {
	case CMake:
		return "cmake --build <build folder> --target clean"
	case Dotnet:
		return "dotnet clean"
	case Gradle:
		return "gradle clean"
	case Maven:
		return "mvn clean"
	case Flutter:
		return "flutter clean"
	}
	return first.String()
}

// Tool returns the program the project needs on PATH, or "" if it needs none.
func (p *Project) Tool() string {
	if len(p.Commands) == 0 {
		return ""
	}
	return p.Commands[0].Tool
}

// nativeCommands returns the clean commands for a project. CMake is handled
// separately because its commands depend on the generated build folders.
//
// Maven and Gradle may download: they load a project's plugins before cleaning
// it, so offline they could not clean projects whose plugins are not cached.
// Cargo and Go need nothing extra to clean, so they run offline.
func nativeCommands(p *Project) []Command {
	switch p.Kind {
	case Maven:
		return []Command{{Tool: "mvn", Args: []string{"-B", "clean"}}}
	case Gradle:
		return []Command{{Tool: "gradle", Args: []string{"--no-daemon", "--console=plain", "clean"}}}
	case Go:
		return []Command{{Tool: "go", Args: []string{"clean", "./..."}, Env: []string{
			"GOWORK=off",        // also works for modules a parent go.work omits
			"GOTOOLCHAIN=local", // never download a toolchain
			"GOPROXY=off",       // never download modules
			"GOFLAGS=",          // a stray -modcache here would wipe the shared cache
		}}}
	case Cargo:
		// Pin the output folder so that a machine-wide shared target folder
		// from the user's Cargo configuration is never cleaned.
		target := filepath.Join(p.Dir, "target")
		return []Command{{Tool: "cargo", Args: []string{"clean"}, Env: []string{
			"CARGO_TARGET_DIR=" + target,
			"CARGO_BUILD_BUILD_DIR=" + target,
			"CARGO_NET_OFFLINE=true",
			"RUSTUP_AUTO_INSTALL=0",
		}}}
	case Swift:
		return []Command{{Tool: "swift", Args: []string{"package", "clean"}}}
	case Make:
		return []Command{{Tool: "make", Args: []string{"clean"}}}
	case Flutter:
		return []Command{{Tool: "flutter", Args: []string{"--no-version-check", "clean"}}}
	case Dotnet:
		var out []Command
		for _, f := range p.files {
			for _, cfg := range []string{"Debug", "Release"} {
				out = append(out, Command{Tool: "dotnet",
					Args: []string{"clean", f, "-c", cfg, "--nologo"},
					Env:  []string{"DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1"}})
			}
		}
		return out
	}
	return nil
}
