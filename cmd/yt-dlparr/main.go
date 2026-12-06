package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/rtaz03/yt-dlparr/web"
)

var version = "dev"

var _ = web.FS

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("yt-dlparr", flag.ContinueOnError)
	fset.SetOutput(stderr)
	showVersion := fset.Bool("version", false, "print the version and exit")

	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *showVersion {
		_, _ = fmt.Fprintf(stdout, "yt-dlparr %s\n", version)
		return 0
	}

	_, _ = fmt.Fprintln(stderr, "yt-dlparr: not implemented yet")
	return 2
}
