// Command hadr is version control for decisions.
//
// With agents writing most of the code, decisions become the scarce artifact
// and code the cheap one. Git versions the code; hadr versions the why:
// decision records that live in the repo as markdown, a gate that keeps
// decision-shaped changes from merging without a record, and a git trailer
// that links implementing commits back to the decision they implement.
package main

import (
	"fmt"
	"os"
	"strings"
)

const version = "0.2.0"

const usage = `hadr — version control for decisions

usage:
  hadr init                 scaffold hadr.yaml + decisions/ + record 0001
  hadr new <title>          create the next-numbered decision record
  hadr check [base]         the gate: judge HEAD against a base branch
                            (default: origin's default branch)
  hadr index                regenerate the records index
  hadr query <terms...>     ranked full-text search over records
  hadr version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "init":
		err = cmdInit()
	case "new":
		if len(args) == 0 {
			err = fmt.Errorf("usage: hadr new <title>")
			break
		}
		err = cmdNew(strings.Join(args, " "))
	case "check":
		switch len(args) {
		case 0:
			err = cmdCheck("")
		case 1:
			err = cmdCheck(args[0])
		default:
			err = fmt.Errorf("usage: hadr check [base]   (e.g. hadr check origin/main)")
		}
	case "index":
		err = cmdIndex()
	case "query":
		if len(args) == 0 {
			err = fmt.Errorf("usage: hadr query <terms...>")
			break
		}
		err = cmdQuery(args)
	case "version":
		fmt.Println("hadr", version)
	default:
		fmt.Fprintf(os.Stderr, "hadr: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "hadr:", err)
		os.Exit(1)
	}
}
