// Command cruftoff cleans build output of software projects found under a
// folder, using each language's own tooling.
package main

import (
	"os"

	"github.com/converixa/lang-project-cleaner/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
