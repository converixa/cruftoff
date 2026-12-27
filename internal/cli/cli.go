// Package cli implements the cruftoff command line.
package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/converixa/lang-project-cleaner/internal/cleaner"
	"github.com/converixa/lang-project-cleaner/internal/disk"
	"github.com/converixa/lang-project-cleaner/internal/project"
	"github.com/converixa/lang-project-cleaner/internal/runlog"
)

// Version is the release version. Release builds may override it with
// -ldflags "-X github.com/converixa/lang-project-cleaner/internal/cli.Version=1.2.3".
var Version = "0.1.0"

// listLimit is the largest number of projects listed one by one. Above it,
// only a count per language is shown.
const listLimit = 30

// Exit codes.
const (
	exitOK     = 0
	exitFailed = 1 // some projects failed, or the run was interrupted
	exitUsage  = 2
)

const helpText = `cruftoff %s - clean build output of software projects, using their own tools

Usage:
  cruftoff <folder> <action> [include|exclude <languages>]
  cruftoff --help | --version

Arguments:
  <folder>     Folder to scan. All projects below it are found recursively.
  <action>     dry-run   show what would be cleaned, and change nothing
               clean     show the same, ask for confirmation, then clean
  include      Clean only the listed languages.
  exclude      Clean everything except the listed languages.
  <languages>  Comma-separated, in lowercase:
               %s

Examples:
  cruftoff ~/projects dry-run
  cruftoff ~/projects clean
  cruftoff ~/projects clean include java,go
  cruftoff ~/projects dry-run exclude python

The project you run cruftoff from is always skipped. Shared package caches and
installed dependencies are never touched. Language tools such as mvn or cargo
must be on PATH. Each cleanup is logged in a logs folder beside the program.
`

// Run executes the command line and returns the process exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(stdout, "cruftoff %s\nRun 'cruftoff --help' to see how to use it.\n", Version)
		return exitOK
	}
	opts, err := parseArgs(args)
	if err != nil {
		return usageError(stderr, err)
	}
	if opts.help {
		fmt.Fprintf(stdout, helpText, Version, strings.Join(project.Languages(), ", "))
		return exitOK
	}
	if opts.version {
		fmt.Fprintf(stdout, "cruftoff %s\n", Version)
		return exitOK
	}

	root, err := resolveDir(opts.dir)
	if err != nil {
		return usageError(stderr, err)
	}
	// Without these the current project could not be protected, so stop.
	workDir, err := os.Getwd()
	if err != nil {
		return usageError(stderr, fmt.Errorf("cannot determine the current folder: %w", err))
	}
	exeDir, err := executableDir()
	if err != nil {
		return usageError(stderr, fmt.Errorf("cannot locate the cruftoff program: %w", err))
	}

	fmt.Fprintf(stderr, "Scanning %s ...\n", show(root))
	scan := project.Scan(root)
	project.Protect(scan.Projects, workDir, exeDir)
	var projects []*project.Project
	for _, p := range scan.Projects {
		if opts.wants(p.Language()) {
			projects = append(projects, p)
		}
	}

	missing := cleaner.MissingTools(projects)
	ready := printScope(stdout, root, projects, missing)
	if n := len(scan.Unreadable); n > 0 {
		fmt.Fprintf(stdout, "\nCould not read %d folder(s), for example %s\n", n, show(scan.Unreadable[0]))
	}
	switch {
	case opts.dryRun:
		fmt.Fprintln(stdout, "\nDry run: nothing was deleted.")
		return exitOK
	case ready == 0:
		fmt.Fprintln(stdout, "\nNothing to clean.")
		return exitOK
	case !confirm(stdin, stdout, ready):
		fmt.Fprintln(stdout, "Cancelled: nothing was deleted.")
		return exitOK
	}
	return clean(root, exeDir, projects, stdout, stderr)
}

func usageError(w io.Writer, err error) int {
	fmt.Fprintf(w, "cruftoff: %v\nRun 'cruftoff --help' to see how to use it.\n", err)
	return exitUsage
}

func resolveDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return "", fmt.Errorf("cannot open the scan folder: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("cannot open the scan folder: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", show(dir))
	}
	return abs, nil
}

func executableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}

// show quotes a path only when it holds characters that could upset a terminal.
func show(path string) string {
	for _, r := range path {
		if !strconv.IsPrint(r) {
			return strconv.Quote(path)
		}
	}
	return path
}

func plural(n int) string {
	if n == 1 {
		return "1 project"
	}
	return fmt.Sprintf("%d projects", n)
}

// printScope shows what a cleanup covers, and returns how many projects it can
// clean.
func printScope(w io.Writer, root string, projects []*project.Project, missing map[string][]*project.Project) int {
	byLang := map[string][]*project.Project{}
	var langs []string
	var protected []*project.Project
	total := 0
	for _, p := range projects {
		if p.SkipReason != "" {
			protected = append(protected, p)
			continue
		}
		l := p.Language()
		if byLang[l] == nil {
			langs = append(langs, l)
		}
		byLang[l] = append(byLang[l], p)
		total++
	}
	relative := func(p *project.Project) string {
		if rel, err := filepath.Rel(root, p.Dir); err == nil {
			return show(rel)
		}
		return show(p.Dir)
	}

	fmt.Fprintf(w, "\nFound %s to clean in %s\n", plural(total), show(root))
	for _, l := range langs {
		if total > listLimit {
			fmt.Fprintf(w, "  %-12s %s\n", l, plural(len(byLang[l])))
			continue
		}
		fmt.Fprintf(w, "\n%s (%d)\n", l, len(byLang[l]))
		for _, p := range byLang[l] {
			fmt.Fprintf(w, "  %s  [%s]\n", relative(p), p.Action())
		}
	}

	if len(protected) > 0 {
		fmt.Fprintf(w, "\nAlways skipped (%d)\n", len(protected))
		for i, p := range protected {
			if i == listLimit {
				fmt.Fprintf(w, "  ... and %d more\n", len(protected)-i)
				break
			}
			fmt.Fprintf(w, "  %s  [%s: %s]\n", relative(p), p.Language(), p.SkipReason)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintln(w, "\nMissing tools: not on PATH, so these projects will be skipped")
		var tools []string
		for t := range missing {
			tools = append(tools, t)
		}
		sort.Strings(tools)
		for _, t := range tools {
			fmt.Fprintf(w, "  %-8s needed by %s (%s)\n", t, plural(len(missing[t])), missing[t][0].Language())
			total -= len(missing[t])
		}
	}
	return total
}

func confirm(stdin io.Reader, stdout io.Writer, n int) bool {
	fmt.Fprintf(stdout, "\nClean %s? [y/N] ", plural(n))
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil {
		fmt.Fprintln(stdout) // input ended without Enter
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

func clean(root, exeDir string, projects []*project.Project, stdout, stderr io.Writer) int {
	logDirs := []string{filepath.Join(exeDir, "logs")}
	if cache, err := os.UserCacheDir(); err == nil {
		logDirs = append(logDirs, filepath.Join(cache, "cruftoff", "logs"))
	}
	log, err := runlog.Create(logDirs, Version, root, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "cruftoff: cannot create a log file, so nothing was deleted: %v\n", err)
		return exitFailed
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	freeBefore, freeErr := disk.Free(root)
	var reclaimed int64
	counts := map[cleaner.Status]int{}
	fmt.Fprintln(stdout)
	total, step := 0, 0
	for _, p := range projects {
		if p.SkipReason == "" {
			total++
		}
	}
	for _, p := range projects {
		announced := p.SkipReason == "" && ctx.Err() == nil
		if announced {
			step++
			fmt.Fprintf(stdout, "[%d/%d] %s  %s ... ", step, total, p.Language(), show(p.Dir))
		}
		r := cleaner.Clean(ctx, p)
		log.Add(r)
		counts[r.Status]++
		reclaimed += r.Reclaimed
		if !announced {
			continue
		}
		fmt.Fprint(stdout, strings.ToLower(string(r.Status)))
		if r.Status == cleaner.Cleaned {
			fmt.Fprintf(stdout, ", %s", disk.Format(r.Reclaimed))
		}
		if r.Detail != "" {
			fmt.Fprintf(stdout, " (%s)", r.Detail)
		}
		if n := len(r.Kept); n > 0 {
			fmt.Fprintf(stdout, " (kept %d unconfirmed folder(s), see log)", n)
		}
		fmt.Fprintln(stdout)
	}

	var parts []string
	for _, s := range []cleaner.Status{cleaner.Cleaned, cleaner.Nothing, cleaner.Failed, cleaner.Skipped, cleaner.Cancelled} {
		if counts[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[s], strings.ToLower(string(s))))
		}
	}
	summary := fmt.Sprintf("Projects: %s\nTotal reclaimed: %s", strings.Join(parts, ", "), disk.Format(reclaimed))
	if freeAfter, err := disk.Free(root); err == nil && freeErr == nil {
		summary += fmt.Sprintf("\nFree disk space: %s before, %s after (%s, including changes by other programs)",
			disk.Format(freeBefore), disk.Format(freeAfter), disk.FormatChange(freeAfter-freeBefore))
	}
	err = log.Close(summary)
	fmt.Fprintf(stdout, "\n%s\nLog: %s\n", summary, show(log.Path))
	if err != nil {
		fmt.Fprintf(stderr, "cruftoff: the log is incomplete: %v\n", err)
		return exitFailed
	}
	if counts[cleaner.Failed] > 0 || counts[cleaner.Cancelled] > 0 {
		return exitFailed
	}
	return exitOK
}
