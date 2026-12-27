// Command build compiles cruftoff for the platforms that are released. Run it
// from the repository root:
//
//	go run ./scripts/build [version]
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// platforms are the released builds. Others can be built from source.
var platforms = []string{
	"darwin/amd64", "darwin/arm64",
	"linux/amd64", "linux/arm", "linux/arm64",
	"windows/amd64", "windows/arm64",
}

func main() {
	if err := build(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}
}

func build(args []string) error {
	ldflags := "-s -w"
	if len(args) > 0 {
		ldflags += " -X github.com/converixa/lang-project-cleaner/internal/cli.Version=" + args[0]
	}
	for _, platform := range platforms {
		system, arch, _ := strings.Cut(platform, "/")
		out := filepath.Join("dist", fmt.Sprintf("cruftoff-%s-%s", system, arch))
		if system == "windows" {
			out += ".exe"
		}
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags, "-o", out, "./cmd/cruftoff")
		cmd.Env = append(os.Environ(), "GOOS="+system, "GOARCH="+arch, "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", platform, err)
		}
		fmt.Println(out)
	}
	return nil
}
