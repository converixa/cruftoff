// Package cleaner runs the clean step of a project and measures its effect.
package cleaner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/converixa/lang-project-cleaner/internal/disk"
	"github.com/converixa/lang-project-cleaner/internal/project"
)

// Status is the outcome of cleaning one project.
type Status string

const (
	Cleaned   Status = "CLEANED"
	Nothing   Status = "NOTHING TO CLEAN"
	Failed    Status = "FAILED"
	Skipped   Status = "SKIPPED"
	Cancelled Status = "CANCELLED"
)

// commandTimeout stops a clean command that hangs.
const commandTimeout = 15 * time.Minute

// Result describes what happened to one project.
type Result struct {
	Project   *project.Project
	Status    Status
	Reclaimed int64
	Removed   []string // folders deleted without a native tool
	Kept      []string // folders left alone because they may hold source code
	Detail    string   // reason for a failure or skip
	Output    string   // last output of a failed command
}

// MissingTools returns the tools that projects need but PATH does not provide,
// with the projects affected.
func MissingTools(projects []*project.Project) map[string][]*project.Project {
	missing := map[string][]*project.Project{}
	known := map[string]bool{}
	for _, p := range projects {
		tool := p.Tool()
		if tool == "" || p.SkipReason != "" {
			continue
		}
		found, checked := known[tool]
		if !checked {
			_, err := exec.LookPath(tool)
			found = err == nil
			known[tool] = found
		}
		if !found {
			missing[tool] = append(missing[tool], p)
		}
	}
	return missing
}

// Clean cleans one project.
func Clean(ctx context.Context, p *project.Project) Result {
	r := Result{Project: p}
	switch {
	case p.SkipReason != "":
		r.Status, r.Detail = Skipped, p.SkipReason
	case ctx.Err() != nil:
		r.Status = Cancelled
	case len(p.Commands) == 0:
		deleteGenerated(ctx, &r)
	default:
		runNative(ctx, &r)
	}
	return r
}

func runNative(ctx context.Context, r *Result) {
	p := r.Project
	path, err := exec.LookPath(p.Tool())
	if err != nil {
		r.Status, r.Detail = Skipped, p.Tool()+" is not on PATH"
		return
	}
	// A CMake build folder may lie outside the project folder.
	measured := []string{p.Dir}
	if p.Kind == project.CMake {
		for _, c := range p.Commands {
			if dir := c.Args[1]; !project.Within(dir, p.Dir) && !contains(measured, dir) {
				measured = append(measured, dir)
			}
		}
	}
	before := disk.Usage(measured...)
	r.Status = Cleaned
	for _, c := range p.Commands {
		out, err := run(ctx, path, p.Dir, c)
		if err == nil {
			continue
		}
		r.Status, r.Output = Failed, out
		r.Detail = fmt.Sprintf("%s: %v", c, err)
		if ctx.Err() != nil {
			r.Status, r.Detail = Cancelled, "interrupted while running "+c.String()
		}
		break
	}
	// A tool may also write files, such as Gradle's project cache.
	r.Reclaimed = max(0, before-disk.Usage(measured...))
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func run(ctx context.Context, path, dir string, c project.Command) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, c.Args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), c.Env...)
	cmd.WaitDelay = 5 * time.Second // do not wait on orphaned grandchildren
	var out tail
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("stopped after %s", commandTimeout)
	}
	return strings.TrimSpace(string(out)), err
}

func deleteGenerated(ctx context.Context, r *Result) {
	remove, kept := fallbackTargets(ctx, r.Project)
	r.Kept, r.Status = kept, Nothing
	var failures []string
	for _, dir := range remove {
		if ctx.Err() != nil {
			r.Status = Cancelled
			return
		}
		before := disk.Usage(dir)
		err := os.RemoveAll(dir)
		r.Reclaimed += max(0, before-disk.Usage(dir))
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		r.Removed = append(r.Removed, dir)
		r.Status = Cleaned
	}
	if len(failures) > 0 {
		r.Status, r.Detail = Failed, strings.Join(failures, "; ")
	}
}

// tail keeps the last part of what is written to it.
type tail []byte

func (t *tail) Write(p []byte) (int, error) {
	const limit = 4096
	*t = append(*t, p...)
	if n := len(*t); n > limit {
		*t = append(tail(nil), (*t)[n-limit:]...)
	}
	return len(p), nil
}
