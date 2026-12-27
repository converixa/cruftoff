package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The test program stands in for cmake, dotnet and mvn, so the native path can
// be tested on every system without them.
func TestMain(m *testing.M) {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	switch name {
	case "cmake", "dotnet":
		dir := "."
		if name == "cmake" {
			dir = os.Args[2]
		}
		if err := os.Remove(filepath.Join(dir, "big.o")); err != nil && !os.IsNotExist(err) {
			os.Exit(1)
		}
		os.Exit(0)
	case "mvn":
		fmt.Println("[ERROR] boom")
		os.Exit(3)
	}
	os.Exit(m.Run())
}

func fakeTools(t *testing.T, names ...string) {
	t.Helper()
	bin := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if runtime.GOOS == "windows" {
			n += ".exe"
		}
		src, err := os.Open(self)
		if err != nil {
			t.Fatal(err)
		}
		dst, err := os.OpenFile(filepath.Join(bin, n), os.O_CREATE|os.O_WRONLY, 0o755)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(dst, src)
		src.Close()
		if cerr := dst.Close(); err != nil || cerr != nil {
			t.Fatal(err, cerr)
		}
	}
	t.Setenv("PATH", bin)
}

func put(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func run(stdin string, args ...string) (int, string) {
	var out bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &out)
	return code, out.String()
}

func TestArguments(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		args []string
		code int
		want string
	}{
		{nil, 0, "cruftoff " + Version + "\nRun 'cruftoff --help'"},
		{[]string{"--help"}, 0, "Usage:"},
		{[]string{"--version"}, 0, "cruftoff " + Version + "\n"},
		{[]string{dir}, 2, "missing action"},
		{[]string{dir, "wipe"}, 2, "unknown action"},
		{[]string{dir, "clean", "--force"}, 2, "unknown switch"},
		{[]string{dir, "clean", "only", "go"}, 2, "unknown argument"},
		{[]string{dir, "clean", "exclude"}, 2, "needs a list"},
		{[]string{dir, "clean", "exclude", "go,jva"}, 2, `unknown language "jva"`},
		{[]string{filepath.Join(dir, "none"), "clean"}, 2, "cannot open"},
		{[]string{dir, "clean"}, 0, "Nothing to clean."},
	}
	for _, tt := range tests {
		code, out := run("", tt.args...)
		if code != tt.code || !strings.Contains(out, tt.want) {
			t.Errorf("%v: exit %d, output:\n%s", tt.args, code, out)
		}
	}
}

func TestFilters(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"g/go.mod", "p/setup.py", "n/package.json"} {
		put(t, filepath.Join(dir, f), nil)
	}
	for args, want := range map[string]string{
		"": "go javascript python", "include go,python": "go python",
		"include go, python": "go python", "include=go": "go", "exclude go": "javascript python",
	} {
		_, out := run("", append([]string{dir, "dry-run"}, strings.Fields(args)...)...)
		var got []string
		for _, l := range []string{"go", "javascript", "python"} {
			if strings.Contains(out, "\n"+l+" (1)\n") {
				got = append(got, l)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: got %v, want %s", args, got, want)
		}
	}
}

func TestLongListShowsCounts(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i <= listLimit; i++ {
		put(t, filepath.Join(dir, fmt.Sprintf("proj%d", i), "setup.py"), nil)
	}
	_, out := run("", dir, "dry-run")
	if !strings.Contains(out, fmt.Sprintf("python       %d projects", listLimit+1)) || strings.Contains(out, "proj1 ") {
		t.Errorf("output:\n%s", out)
	}
}

func TestCleanRun(t *testing.T) {
	fakeTools(t, "cmake", "dotnet", "mvn")
	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	put(t, filepath.Join(app, "CMakeLists.txt"), nil)
	put(t, filepath.Join(app, "build", "CMakeCache.txt"), []byte("CMAKE_HOME_DIRECTORY:INTERNAL="+filepath.ToSlash(app)))
	object := filepath.Join(app, "build", "big.o")
	put(t, object, bytes.Repeat([]byte("x"), 2_000_000))
	netObject := filepath.Join(dir, "net", "big.o")
	put(t, filepath.Join(dir, "net", "a.csproj"), nil)
	put(t, netObject, bytes.Repeat([]byte("x"), 2_000_000))
	put(t, filepath.Join(dir, "bad", "pom.xml"), []byte("<project/>"))
	put(t, filepath.Join(dir, "rs", "Cargo.toml"), nil) // cargo is not on PATH

	for _, answer := range []string{"", "n\n", "maybe\n"} {
		if code, out := run(answer, dir, "clean"); code != 0 || !strings.Contains(out, "nothing was deleted") {
			t.Fatalf("answer %q: exit %d\n%s", answer, code, out)
		}
	}
	if _, err := os.Stat(object); err != nil {
		t.Fatal("deleted without confirmation")
	}

	code, out := run("y\n", dir, "clean")
	if code != 1 { // one project fails
		t.Errorf("exit %d", code)
	}
	for _, f := range []string{object, netObject} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s was not cleaned", f)
		}
	}
	for _, want := range []string{"cargo    needed by 1 project (rust)", "Clean 3 projects?",
		"2 cleaned, 1 failed, 1 skipped", "Total reclaimed: 4.0", "Free disk space: "} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	m := regexp.MustCompile(`(?m)^Log: (.+)$`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no log path in:\n%s", out)
	}
	log, err := os.ReadFile(strings.TrimSpace(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CLEANED", "FAILED", "SKIPPED", "[ERROR] boom", "cargo is not on PATH", "Total reclaimed"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("missing %q in log:\n%s", want, log)
		}
	}
}
