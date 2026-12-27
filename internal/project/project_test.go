package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tree creates files, given as path/content pairs, in a new folder.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func found(root string, r Result) string {
	var out []string
	for _, p := range r.Projects {
		rel, _ := filepath.Rel(root, p.Dir)
		out = append(out, string(p.Kind)+":"+filepath.ToSlash(rel))
	}
	return strings.Join(out, " ")
}

func TestScan(t *testing.T) {
	const flutter = "dependencies:\n  flutter:\n    sdk: flutter\n"
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"nested projects of several languages",
			map[string]string{"a/go.mod": "", "a/ui/package.json": "", "a/b/c/d/setup.py": ""},
			"go:a node:a/ui python:a/b/c/d"},
		{"dependency, hidden and output folders are not entered",
			map[string]string{"package.json": "", "node_modules/x/package.json": "", "dist/package.json": "",
				".cache/go.mod": "", "env/pyvenv.cfg": "", "env/setup.py": "", "pkg/mod/x/go.mod": ""},
			"node:."},
		{"maven modules belong to their parent, others stand alone",
			map[string]string{"pom.xml": "<project><modules><module>a</module></modules></project>",
				"a/pom.xml": "<project><modules><module>../b</module></modules></project>",
				"b/pom.xml": "<project/>", "c/pom.xml": "<project/>"},
			"maven:. maven:c"},
		{"gradle subprojects belong to the settings folder",
			map[string]string{"settings.gradle.kts": "", "a/build.gradle": "", "b/settings.gradle": ""},
			"gradle:. gradle:b"},
		{"cargo workspace members and exclusions",
			map[string]string{"Cargo.toml": "[workspace]\nexclude = [\n \"x\",\n]\n", "a/Cargo.toml": "", "x/Cargo.toml": ""},
			"cargo:. cargo:x"},
		{"dotnet projects in and out of a solution",
			map[string]string{"s.sln": `Project("{F}") = "a", "a\a.csproj", "{1}"`, "a/a.csproj": "", "b/b.csproj": ""},
			"dotnet:. dotnet:b"},
		{"native solutions are not dotnet",
			map[string]string{"s.sln": `Project("{8}") = "a", "a.vcxproj", "{1}"`}, ""},
		{"flutter platform folders belong to the app",
			map[string]string{"pubspec.yaml": flutter, "android/settings.gradle": "", "linux/CMakeLists.txt": "", "tool/pubspec.yaml": "name: x"},
			"flutter:. dart:tool"},
		{"a makefile needs C sources and a clean target",
			map[string]string{"a/Makefile": "clean:\n", "a/x.c": "", "b/Makefile": "clean:\n", "c/Makefile": "all:\n", "c/x.c": "", "d/Makefile": "clean := 1\n", "d/x.c": ""},
			"make:a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tree(t, tt.files)
			if got := found(root, Scan(root)); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestScanDoesNotFollowLinks(t *testing.T) {
	outside := tree(t, map[string]string{"go.mod": ""})
	root := tree(t, map[string]string{"a/go.mod": ""})
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("cannot create links:", err)
	}
	if got := found(root, Scan(root)); got != "go:a" {
		t.Errorf("got %s", got)
	}
}

func TestCMakeBuildTrees(t *testing.T) {
	root := tree(t, map[string]string{"app/CMakeLists.txt": "", "app/build/dbg/_deps/z/CMakeLists.txt": ""})
	app := filepath.Join(root, "app")
	cache := func(dir, source, extra string) {
		_ = os.MkdirAll(dir, 0o755)
		text := "CMAKE_HOME_DIRECTORY:INTERNAL=" + filepath.ToSlash(source) + "\n" + extra
		if err := os.WriteFile(filepath.Join(dir, "CMakeCache.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cache(filepath.Join(app, "build", "dbg"), app, "")
	cache(filepath.Join(root, "sibling"), app, "CMAKE_CONFIGURATION_TYPES:STRING=Debug;Release\n")
	cache(filepath.Join(app, "moved"), filepath.Join(root, "gone"), "")

	r := Scan(root)
	if got := found(root, r); got != "cmake:app" {
		t.Fatalf("got %s", got)
	}
	if n := len(r.Projects[0].Commands); n != 3 {
		t.Errorf("got %d commands, want 3: %v", n, r.Projects[0].Commands)
	}
}

func TestProtect(t *testing.T) {
	files := map[string]string{
		"mono/go.mod": "module x", "mono/ui/package.json": "", "mono/deep/dir/f": "",
		"other/go.mod": "module y", "outer/setup.py": "",
		"outer/tool/go.mod": "module " + ToolModule + "\n",
		"inst/package.json": "", "inst/bin/f": "",
	}
	root := tree(t, files)
	r := Scan(root)
	Protect(r.Projects, filepath.Join(root, "mono", "deep", "dir"), filepath.Join(root, "inst", "bin"))
	var clean []string
	for _, p := range r.Projects {
		if p.SkipReason == "" {
			clean = append(clean, filepath.Base(p.Dir))
		}
	}
	if got := strings.Join(clean, " "); got != "other" {
		t.Errorf("unprotected: %q, want only other", got)
	}
}

func TestParseLanguage(t *testing.T) {
	for in, want := range map[string]string{"java": "java", "c++": "cpp", "C#": "csharp", "node": "javascript", "cobol": ""} {
		if got, _ := ParseLanguage(in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
