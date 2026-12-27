package cleaner

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/converixa/lang-project-cleaner/internal/project"
)

// generated lists what may be deleted for projects without a native clean.
type generated struct {
	anywhere []string // tool caches, at any depth
	atRoot   []string // tool output with an unmistakable name
	// ifIgnored are names that could also hold source code, so they are only
	// deleted when Git confirms that the folder is ignored.
	ifIgnored []string
}

var generatedBy = map[project.Kind]generated{
	project.Python: {
		anywhere:  []string{"__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache"},
		ifIgnored: []string{"build", "dist", "htmlcov"},
	},
	project.Node: {
		atRoot: []string{".next", ".nuxt", ".svelte-kit", ".turbo", ".parcel-cache",
			".angular/cache", ".nyc_output"},
		ifIgnored: []string{"build", "dist", "out", "coverage", ".output"},
	},
	project.Dart:  {ifIgnored: []string{"build"}},
	project.CMake: {ifIgnored: []string{"build", "out"}},
}

// notSearched are folders never entered when looking for caches.
var notSearched = map[string]bool{"node_modules": true, "vendor": true, "site-packages": true}

// fallbackTargets returns the generated folders of p that are safe to delete,
// and those left alone because they may hold source code.
func fallbackTargets(ctx context.Context, p *project.Project) (remove, kept []string) {
	g := generatedBy[p.Kind]
	repo := openRepo(ctx, p.Dir)

	consider := func(rel string, needIgnored bool) {
		path := filepath.Join(p.Dir, filepath.FromSlash(rel))
		// Lstat, so that a link to a folder elsewhere is never a target.
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			return
		}
		if repo.tracks(rel) || needIgnored && !repo.ignores(ctx, rel) {
			kept = append(kept, path)
			return
		}
		remove = append(remove, path)
	}

	for _, rel := range g.atRoot {
		consider(rel, false)
	}
	for _, rel := range g.ifIgnored {
		consider(rel, true)
	}
	if len(g.anywhere) > 0 {
		for _, rel := range findCaches(p.Dir, g.anywhere, remove) {
			consider(rel, false)
		}
	}
	return remove, kept
}

// findCaches returns slash-separated paths, relative to root, of folders with
// one of the given names, leaving out anything inside the folders in skip.
func findCaches(root string, names, skip []string) []string {
	want, skipped := map[string]bool{}, map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	for _, s := range skip {
		skipped[s] = true
	}
	var out []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() || path == root {
			return nil
		}
		if want[d.Name()] {
			if rel, err := filepath.Rel(root, path); err == nil {
				out = append(out, filepath.ToSlash(rel))
			}
			return filepath.SkipDir
		}
		if strings.HasPrefix(d.Name(), ".") || notSearched[d.Name()] || skipped[path] {
			return filepath.SkipDir
		}
		if _, err := os.Lstat(filepath.Join(path, "pyvenv.cfg")); err == nil {
			return filepath.SkipDir // a virtual environment
		}
		return nil
	})
	return out
}

// repo answers questions about the Git repository around a folder. Outside a
// repository, or without Git, nothing is tracked and nothing is ignored.
type repo struct {
	git, dir string
	tracked  []string // slash-separated, relative to dir
}

func openRepo(ctx context.Context, dir string) *repo {
	git, err := exec.LookPath("git")
	if err != nil {
		return &repo{}
	}
	out, err := exec.CommandContext(ctx, git, "-C", dir, "ls-files", "-z").Output()
	if err != nil {
		return &repo{}
	}
	return &repo{git: git, dir: dir, tracked: strings.Split(string(out), "\x00")}
}

// tracks reports whether Git tracks any file under rel.
func (r *repo) tracks(rel string) bool {
	for _, f := range r.tracked {
		if strings.HasPrefix(f, rel+"/") {
			return true
		}
	}
	return false
}

func (r *repo) ignores(ctx context.Context, rel string) bool {
	return r.git != "" &&
		exec.CommandContext(ctx, r.git, "-C", r.dir, "check-ignore", "-q", "--", rel).Run() == nil
}
