// Package runlog writes the record of a cleanup run.
package runlog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/converixa/lang-project-cleaner/internal/cleaner"
	"github.com/converixa/lang-project-cleaner/internal/disk"
)

// Log is an open log file. Entries are written as projects finish, so an
// interrupted run still leaves a record of what was cleaned.
type Log struct {
	Path string
	f    *os.File
	err  error
}

// Create opens a new log in the first of dirs that can be written to.
func Create(dirs []string, version, scanDir string, start time.Time) (*Log, error) {
	var firstErr error
	for _, dir := range dirs {
		f, err := create(dir, start)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		l := &Log{Path: f.Name(), f: f}
		l.printf("cruftoff %s cleanup log\nStarted:     %s\nScan folder: %s\n\n",
			version, start.Format(time.RFC3339), scanDir)
		return l, nil
	}
	return nil, firstErr
}

func create(dir string, start time.Time) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	base := "cruftoff-" + start.Format("20060102-150405")
	for i := 1; ; i++ {
		name := base + ".log"
		if i > 1 {
			name = fmt.Sprintf("%s-%d.log", base, i)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !os.IsExist(err) {
			return f, err
		}
	}
}

func (l *Log) printf(format string, args ...any) {
	if _, err := fmt.Fprintf(l.f, format, args...); err != nil && l.err == nil {
		l.err = err
	}
}

// Add records the outcome of one project.
func (l *Log) Add(r cleaner.Result) {
	l.printf("%-16s  %-10s  %10s  %q  (%s)\n", r.Status, r.Project.Language(),
		disk.Format(r.Reclaimed), r.Project.Dir, r.Project.Action())
	if r.Detail != "" {
		l.printf("    reason:  %s\n", r.Detail)
	}
	for _, d := range r.Removed {
		l.printf("    deleted: %q\n", d)
	}
	for _, d := range r.Kept {
		l.printf("    kept:    %q (Git does not confirm it is generated)\n", d)
	}
	if r.Output != "" {
		l.printf("    output:\n      %s\n", strings.ReplaceAll(r.Output, "\n", "\n      "))
	}
}

// Close writes the summary and closes the file. It returns the first error met
// while writing the log.
func (l *Log) Close(summary string) error {
	l.printf("\nFinished: %s\n%s\n", time.Now().Format(time.RFC3339), summary)
	if err := l.f.Close(); err != nil && l.err == nil {
		l.err = err
	}
	return l.err
}
