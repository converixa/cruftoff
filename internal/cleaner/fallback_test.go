package cleaner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/converixa/lang-project-cleaner/internal/project"
)

func write(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func check(t *testing.T, root string, gone, left []string) {
	t.Helper()
	for _, n := range gone {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(n))); err == nil {
			t.Errorf("%s should be deleted", n)
		}
	}
	for _, n := range left {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(n))); err != nil {
			t.Errorf("%s should be left: %v", n, err)
		}
	}
}

func TestFallbackOutsideGit(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/__pycache__/x", ".venv/__pycache__/x", "env/pyvenv.cfg", "env/__pycache__/x",
		"node_modules/n/__pycache__/x", "build/x", "main.py")
	r := Clean(context.Background(), &project.Project{Dir: root, Kind: project.Python})
	if r.Status != Cleaned || r.Reclaimed <= 0 || len(r.Kept) != 1 {
		t.Errorf("unexpected result: %+v", r)
	}
	check(t, root, []string{"a/__pycache__"},
		[]string{".venv/__pycache__", "env/__pycache__", "node_modules/n/__pycache__", "build/x", "main.py"})
}

func TestFallbackInGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	root := filepath.Join(repo, "app") // a project below the repository root
	write(t, root, "dist/x", "build/x", "out/x", ".next/x", ".turbo/tracked", "node_modules/d/x", "package.json")
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("dist/\nout/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "app/.turbo"}, {"add", "-f", "app/out"}} {
		if b, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, b)
		}
	}
	Clean(context.Background(), &project.Project{Dir: root, Kind: project.Node})
	check(t, root, []string{"dist", ".next"},
		[]string{"build/x", "out/x", ".turbo/tracked", "node_modules/d/x", "package.json"})
}

func TestFallbackLeavesLinks(t *testing.T) {
	outside, root := t.TempDir(), t.TempDir()
	write(t, outside, "precious")
	if err := os.Symlink(outside, filepath.Join(root, "__pycache__")); err != nil {
		t.Skip("cannot create links:", err)
	}
	r := Clean(context.Background(), &project.Project{Dir: root, Kind: project.Python})
	if r.Status != Nothing {
		t.Errorf("got %s", r.Status)
	}
	check(t, outside, nil, []string{"precious"})
}

func TestProtectedAndCancelledAreUntouched(t *testing.T) {
	root := t.TempDir()
	write(t, root, "__pycache__/x")
	p := &project.Project{Dir: root, Kind: project.Python, SkipReason: "current"}
	if r := Clean(context.Background(), p); r.Status != Skipped {
		t.Errorf("got %s", r.Status)
	}
	p.SkipReason = ""
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := Clean(ctx, p); r.Status != Cancelled {
		t.Errorf("got %s", r.Status)
	}
	check(t, root, nil, []string{"__pycache__/x"})
}
