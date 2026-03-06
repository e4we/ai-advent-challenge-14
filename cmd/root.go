package cmd

import (
	"flag"
	"fmt"
	"os"
)

// Args holds parsed CLI arguments.
type Args struct {
	ConfigPath string
	Provider   string
	Model      string
	BaseURL    string
	Resume     string
	Verbose    bool
	Command    string // "run" | "status" | "list" | "version"
	CommandArg string // subcommand argument
}

// Parse parses CLI flags and returns the resulting Args.
func Parse() *Args {
	a := &Args{}
	flag.StringVar(&a.ConfigPath, "config", ".agent.json", "config file path")
	flag.StringVar(&a.ConfigPath, "c", ".agent.json", "config file path (shorthand)")
	flag.StringVar(&a.Provider, "provider", "", "override provider")
	flag.StringVar(&a.Provider, "p", "", "override provider (shorthand)")
	flag.StringVar(&a.Model, "model", "", "override model")
	flag.StringVar(&a.Model, "m", "", "override model (shorthand)")
	flag.StringVar(&a.BaseURL, "base-url", "", "LLM API base URL")
	flag.StringVar(&a.Resume, "resume", "", "state file to resume task")
	flag.StringVar(&a.Resume, "r", "", "resume (shorthand)")
	flag.BoolVar(&a.Verbose, "verbose", false, "verbose output")
	flag.BoolVar(&a.Verbose, "v", false, "verbose (shorthand)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: agent [flags] [command]\n\n")
		fmt.Fprintf(os.Stderr, "Commands:\n")
		fmt.Fprintf(os.Stderr, "  run       Start interactive REPL (default)\n")
		fmt.Fprintf(os.Stderr, "  status    Show task state from file\n")
		fmt.Fprintf(os.Stderr, "  list      List saved tasks\n")
		fmt.Fprintf(os.Stderr, "  version   Print version\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	// Subcommand is the first non-flag argument.
	a.Command = "run"
	if flag.NArg() > 0 {
		a.Command = flag.Arg(0)
		if flag.NArg() > 1 {
			a.CommandArg = flag.Arg(1)
		}
	}
	return a
}
