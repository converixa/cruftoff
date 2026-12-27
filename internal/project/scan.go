package project

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Result is the outcome of a scan.
type Result struct {
	Projects   []*Project
	Unreadable []string // folders that could not be read
}

// dependencyDirs hold third-party code or caches, never the user's projects.
var dependencyDirs = map[string]bool{
	"node_modules": true, "bower_components": true, "vendor": true,
	"__pycache__": true, "site-packages": true, "Pods": true,
	"Carthage": true, "DerivedData": true, "_deps": true,
}

// outputDirs are build output folders of a project of the given kind. Copies
// of marker files found inside them are not projects.
var outputDirs = map[Kind][]string{
	Maven: {"target"}, Cargo: {"target"}, Gradle: {"build", "out"},
	Dotnet: {"bin", "obj"}, Node: {"build", "dist", "out"},
	Python: {"build", "dist"}, CMake: {"build", "out"},
	Flutter: {"build"}, Dart: {"build"},
}

type scanner struct {
	root    string
	exclude map[string]bool // absolute folders never entered
	found   []*Project
	caches  []string // folders holding a CMakeCache.txt
	unread  []string
}

// Scan finds every project under root. Root must be absolute and free of
// symbolic links. Links below it are not followed.
func Scan(root string) Result {
	s := &scanner{root: root, exclude: toolchainDirs()}
	s.walk(root)
	projects := merge(s.found)
	attachCommands(projects, s.caches)
	sort.SliceStable(projects, func(i, j int) bool {
		a, b := projects[i], projects[j]
		if a.Language() != b.Language() {
			return a.Language() < b.Language()
		}
		return a.Dir < b.Dir
	})
	return Result{Projects: projects, Unreadable: s.unread}
}

func (s *scanner) walk(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		s.unread = append(s.unread, dir)
		return
	}
	var cmakeCache, cmakeLists bool
	for _, e := range entries {
		switch e.Name() {
		case "pyvenv.cfg":
			return // a Python virtual environment
		case "CMakeCache.txt":
			cmakeCache = true
		case "CMakeLists.txt":
			cmakeLists = true
		}
	}
	if cmakeCache {
		s.caches = append(s.caches, dir)
		if !cmakeLists {
			return // a generated build tree
		}
	}

	here := detect(dir, entries)
	s.found = append(s.found, here...)
	skip := map[string]bool{}
	for _, p := range here {
		for _, n := range outputDirs[p.Kind] {
			skip[n] = true
		}
	}
	for _, e := range entries {
		// IsDir is false for symbolic links, so links are never followed.
		if !e.IsDir() {
			continue
		}
		name, path := e.Name(), filepath.Join(dir, e.Name())
		if skip[name] {
			s.findBuildTrees(path, 2)
			continue
		}
		if strings.HasPrefix(name, ".") || dependencyDirs[name] || s.exclude[path] ||
			(name == "mod" && filepath.Base(dir) == "pkg") { // Go module cache
			continue
		}
		s.walk(path)
	}
}

// findBuildTrees records CMake build trees in an output folder that is not
// otherwise scanned, such as build/ or build/debug/.
func (s *scanner) findBuildTrees(dir string, depth int) {
	if _, err := os.Lstat(filepath.Join(dir, "CMakeCache.txt")); err == nil {
		s.caches = append(s.caches, dir)
		return
	}
	if depth--; depth == 0 {
		return
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() {
			s.findBuildTrees(filepath.Join(dir, e.Name()), depth)
		}
	}
}

// toolchainDirs lists installed toolchains and shared caches outside hidden
// folders, which must never be treated as the user's projects.
func toolchainDirs() map[string]bool {
	out := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		out[filepath.Clean(p)] = true
		if r, err := filepath.EvalSymlinks(p); err == nil {
			out[r] = true
		}
	}
	for _, v := range []string{"GOROOT", "GOMODCACHE", "GOCACHE", "CARGO_HOME", "RUSTUP_HOME",
		"GRADLE_USER_HOME", "NUGET_PACKAGES", "FLUTTER_ROOT", "PUB_CACHE"} {
		add(os.Getenv(v))
	}
	if home, err := os.UserHomeDir(); err == nil {
		switch runtime.GOOS {
		case "darwin":
			add(filepath.Join(home, "Library"))
		case "windows":
			add(filepath.Join(home, "AppData"))
		}
	}
	return out
}

// ancestors calls f for each parent folder of dir, nearest first, until f
// returns true. It reports whether f did.
func ancestors(dir string, f func(string) bool) bool {
	for {
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		if f(up) {
			return true
		}
		dir = up
	}
}

// merge drops projects that the clean command of another project covers.
func merge(found []*Project) []*Project {
	byKind := map[Kind]map[string]*Project{}
	for _, p := range found {
		if byKind[p.Kind] == nil {
			byKind[p.Kind] = map[string]*Project{}
		}
		byKind[p.Kind][p.Dir] = p
	}
	modules := map[string]bool{}
	for dir := range byKind[Maven] {
		for _, m := range mavenModules(dir) {
			if m != dir {
				modules[m] = true
			}
		}
	}

	covered := func(p *Project) bool {
		// Flutter's platform folders build into the Flutter project.
		if p.Kind == Gradle || p.Kind == CMake || p.Kind == Swift {
			child := p.Dir
			if ancestors(p.Dir, func(up string) bool {
				if byKind[Flutter][up] != nil {
					switch filepath.Base(child) {
					case "android", "ios", "macos", "linux", "windows":
						return true
					}
				}
				child = up
				return false
			}) {
				return true
			}
		}
		switch p.Kind {
		case Maven:
			return modules[p.Dir]
		case Gradle:
			return !hasGradleSettings(p.Dir) && ancestors(p.Dir, func(up string) bool {
				return byKind[Gradle][up] != nil && hasGradleSettings(up)
			})
		case Cargo:
			if own, _ := cargoWorkspace(p.Dir); own {
				return false
			}
			return ancestors(p.Dir, func(up string) bool {
				if byKind[Cargo][up] == nil {
					return false
				}
				ws, excluded := cargoWorkspace(up)
				for _, x := range excluded {
					if p.Dir == x || strings.HasPrefix(p.Dir, x+string(filepath.Separator)) {
						return false
					}
				}
				return ws
			})
		case Dotnet:
			return ancestors(p.Dir, func(up string) bool {
				sln := byKind[Dotnet][up]
				return sln != nil && solutionLists(sln, p)
			})
		case CMake, Make:
			// Subfolder lists belong to the top one, and in-source CMake
			// builds generate Makefiles throughout the tree.
			return ancestors(p.Dir, func(up string) bool { return byKind[CMake][up] != nil })
		}
		return false
	}

	var out []*Project
	for _, p := range found {
		if !covered(p) {
			out = append(out, p)
		}
	}
	return out
}

// solutionLists reports whether parent's solutions include all of p's files.
func solutionLists(parent, p *Project) bool {
	listed := map[string]bool{}
	for _, f := range parent.files {
		for _, m := range dotnetProject.FindAllString(readText(parent.Dir, f), -1) {
			listed[strings.ToLower(strings.TrimSpace(m))] = true
		}
	}
	for _, f := range p.files {
		if !listed[strings.ToLower(f)] {
			return false
		}
	}
	return true
}

func attachCommands(projects []*Project, caches []string) {
	for _, p := range projects {
		if p.Kind != CMake {
			p.Commands = nativeCommands(p)
			continue
		}
		for _, c := range caches {
			source, configs := readCMakeCache(c)
			if !Within(source, p.Dir) {
				continue
			}
			base := []string{"--build", c, "--target", "clean"}
			if len(configs) == 0 {
				p.Commands = append(p.Commands, Command{Tool: "cmake", Args: base})
			}
			for _, cfg := range configs {
				args := append(append([]string{}, base...), "--config", cfg)
				p.Commands = append(p.Commands, Command{Tool: "cmake", Args: args})
			}
		}
	}
}

// readCMakeCache returns the source folder a build tree was generated from and
// its configurations, which are empty for single-configuration generators.
func readCMakeCache(dir string) (source string, configs []string) {
	for _, line := range strings.Split(readText(dir, "CMakeCache.txt"), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || value == "" {
			continue
		}
		switch name, _, _ := strings.Cut(key, ":"); name {
		case "CMAKE_HOME_DIRECTORY":
			source = filepath.FromSlash(value)
		case "CMAKE_CONFIGURATION_TYPES":
			configs = strings.Split(value, ";")
		}
	}
	return source, configs
}

// Within reports whether path is root or lies inside it. It compares file
// identity, so it holds on case-insensitive systems and through links.
func Within(path, root string) bool {
	if path == "" {
		return false
	}
	want, err := os.Stat(root)
	if err != nil {
		return false
	}
	same := func(p string) bool {
		got, err := os.Stat(p)
		return err == nil && os.SameFile(got, want)
	}
	return same(path) || ancestors(path, same)
}

// nearestRoot returns the closest folder at or above dir that is a project
// root. The home folder does not count: a stray package.json there would
// otherwise make everything the user owns part of one project.
func nearestRoot(dir string) string {
	home, _ := os.UserHomeDir()
	found := ""
	check := func(d string) bool {
		if d == home {
			return false
		}
		entries, err := os.ReadDir(d)
		if err != nil || len(detect(d, entries)) == 0 {
			return false
		}
		found = d
		return true
	}
	if !check(dir) {
		ancestors(dir, check)
	}
	return found
}

// Protect marks the projects that must never be cleaned: the one containing
// the working directory and this tool's own project.
func Protect(projects []*Project, workDir, exeDir string) {
	type guard struct{ path, reason string }
	const running = "current project (you are running from it)"
	const tool = "cruftoff's own project"

	inside := []guard{{nearestRoot(workDir), running}, {nearestRoot(exeDir), tool}}
	holds := []guard{{workDir, running}, {exeDir, tool}}
	for _, p := range projects {
		if p.Kind == Go && isToolSource(p.Dir) {
			inside = append(inside, guard{p.Dir, tool})
			holds = append(holds, guard{p.Dir, tool})
		}
	}
	for _, p := range projects {
		for _, g := range holds {
			if p.SkipReason == "" && Within(g.path, p.Dir) {
				p.SkipReason = g.reason
			}
		}
		for _, g := range inside {
			if p.SkipReason == "" && g.path != "" && Within(p.Dir, g.path) {
				p.SkipReason = g.reason
			}
		}
	}
}
