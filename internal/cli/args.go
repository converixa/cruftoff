package cli

import (
	"fmt"
	"strings"

	"github.com/converixa/lang-project-cleaner/internal/project"
)

type options struct {
	dir     string
	dryRun  bool
	filter  string // "", "include" or "exclude"
	langs   map[string]bool
	help    bool
	version bool
}

func (o *options) wants(lang string) bool {
	switch o.filter {
	case "include":
		return o.langs[lang]
	case "exclude":
		return !o.langs[lang]
	}
	return true
}

func parseArgs(args []string) (*options, error) {
	o := &options{langs: map[string]bool{}}
	for _, a := range args {
		switch a {
		case "--help", "-h":
			o.help = true
			return o, nil
		case "--version", "-v":
			o.version = true
			return o, nil
		}
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return nil, fmt.Errorf("unknown switch %q", a)
		}
	}

	o.dir = args[0]
	if len(args) < 2 {
		return nil, fmt.Errorf("missing action: add clean or dry-run after the folder")
	}
	switch args[1] {
	case "clean":
	case "dry-run":
		o.dryRun = true
	default:
		return nil, fmt.Errorf("unknown action %q: use clean or dry-run", args[1])
	}
	if len(args) == 2 {
		return o, nil
	}

	// Both "include java,go" and "include=java,go" are accepted.
	filter, first, _ := strings.Cut(args[2], "=")
	if filter != "include" && filter != "exclude" {
		return nil, fmt.Errorf("unknown argument %q: use include or exclude", args[2])
	}
	o.filter = filter
	list := strings.Join(append([]string{first}, args[3:]...), ",")
	for _, name := range strings.Split(list, ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		lang, ok := project.ParseLanguage(name)
		if !ok {
			return nil, fmt.Errorf("unknown language %q: use %s", name,
				strings.Join(project.Languages(), ", "))
		}
		o.langs[lang] = true
	}
	if len(o.langs) == 0 {
		return nil, fmt.Errorf("%s needs a list of languages, such as %s java,go", filter, filter)
	}
	return o, nil
}
