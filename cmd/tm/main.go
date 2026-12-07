// Command tm is the team-memory tool: an MCP server that lets coding agents
// search a team's approved lessons, plus a CLI for people and CI.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hariya99/team-memory/internal/app"
	"github.com/hariya99/team-memory/internal/mcp"
	"github.com/hariya99/team-memory/internal/scaffold"
	"github.com/hariya99/team-memory/internal/search"
)

// version is the release this binary was built from, without the leading "v".
// GoReleaser sets it from the git tag with -ldflags "-X main.version=..."; any
// other build leaves it as "dev", and currentVersion looks further.
var version = "dev"

// currentVersion returns the version reported by `tm version` and to MCP
// clients in serverInfo. It prefers version when the build set it. Otherwise
// it uses the module version Go records in the binary, which is the release
// for `go install github.com/hariya99/team-memory/cmd/tm@v0.2.0` and a
// pseudo-version for a build from a git checkout. Without either it returns
// "dev".
func currentVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return version
}

// usageText is printed for `tm help` and whenever the command line is wrong.
const usageText = `tm — shared, human-approved memory for coding agents

Usage:
  tm init [dir]           add team-memory to a project (knowledge folder, skill, hooks, CI)
  tm serve [--read-only]  run the MCP server on stdio (Claude Code starts this for you)
  tm map [--hook]         list every current lesson (--hook: the session-start version)
  tm search <query>       find lessons for a task  [--limit N] [--domain D] [--type T] [--history]
  tm read <id>            print one lesson
  tm lint [--strict]      check notes: fields, links, review dates, secrets (exit 1 on errors)
  tm stats                which lessons get used and whether they help
  tm version

Environment:
  TM_EMBED_URL     OpenAI-compatible embeddings endpoint, e.g. http://localhost:11434/v1 (Ollama).
                   Unset = keyword search only.
  TM_EMBED_MODEL   embedding model (default nomic-embed-text)
  TM_EMBED_KEY     API key for the endpoint, if it needs one
  TM_EMBED_QUERY_PREFIX, TM_EMBED_DOC_PREFIX
                   task prefixes for queries and lessons (default chosen by model;
                   search_query: / search_document: for nomic-embed-text)
  TM_ORG_DIR       checkout of an organization-wide knowledge repo (optional)
  TM_PERSONAL_DIR  personal notes (default ~/.team-memory/personal)
  TM_PROJECT_DIR   project notes (default <repo>/knowledge)
`

// main dispatches to one run function per subcommand. A failing command
// prints its error and exits 1; a usage mistake exits 2.
func main() {
	if len(os.Args) < 2 {
		fmt.Print(usageText)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "init":
		err = runInit(args)
	case "serve":
		err = runServe(args)
	case "map":
		err = runMap(args)
	case "search":
		err = runSearch(args)
	case "read":
		err = runRead(args)
	case "lint":
		err = runLint(args)
	case "stats":
		err = runStats()
	case "version", "--version":
		fmt.Println("tm", currentVersion())
	case "help", "-h", "--help":
		fmt.Print(usageText)
	default:
		fmt.Fprintf(os.Stderr, "tm: unknown command %q\n\n%s", cmd, usageText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tm:", err)
		os.Exit(1)
	}
}

// load builds the App for the repository that contains the working
// directory, so every command sees the same scopes the agent does.
func load() (*app.App, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return app.New(wd)
}

// runInit implements `tm init [--force] [dir]`. It installs the scaffold into
// dir (the current directory by default), reports what it created, updated
// or left alone, and prints the steps the user still has to take by hand.
func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	force := fs.Bool("force", false, "overwrite existing files")
	fs.Parse(args)
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	written, skipped, err := scaffold.Install(dir, *force)
	for _, w := range written {
		if name, ok := strings.CutSuffix(w, " (updated)"); ok {
			fmt.Println("  updated", name)
		} else {
			fmt.Println("  created", w)
		}
	}
	for _, s := range skipped {
		fmt.Println("  kept   ", s, "(already exists)")
	}
	if err != nil {
		return err
	}
	fmt.Print(`
Done. Next:
  1. Edit .github/CODEOWNERS so each knowledge/<domain>/ folder has an owner.
  2. Check the "Team memory" section added to CLAUDE.md.
  3. Commit and push. Teammates who install tm get the memory automatically.
  4. Try it: start Claude Code, do some work, then run /lesson.
`)
	return nil
}

// runServe implements `tm serve [--read-only]`: it runs the MCP server on
// stdin and stdout until the client closes the connection or tm receives an
// interrupt or termination signal. With --read-only the server does not offer
// the propose tool, so agents cannot write notes.
func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	ro := fs.Bool("read-only", false, "do not offer the propose tool")
	fs.Parse(args)
	a, err := load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s := &mcp.Server{App: a, ReadOnly: *ro, Version: currentVersion()}
	return s.Serve(ctx, &sdk.StdioTransport{})
}

// runMap implements `tm map [--hook]`, which prints every current lesson.
// With --hook it prints the session-start form, which adds instructions for
// the agent; in that form a load error is swallowed so that a broken
// configuration never prevents a coding session from starting.
func runMap(args []string) error {
	fs := flag.NewFlagSet("map", flag.ExitOnError)
	hook := fs.Bool("hook", false, "session-start form with instructions for the agent")
	fs.Parse(args)
	a, err := load()
	if err != nil {
		if *hook {
			return nil // never break a session start
		}
		return err
	}
	fmt.Print(a.Map(*hook))
	return nil
}

// runSearch implements `tm search <query>`. The remaining words form the
// query, and flags may appear before or after them.
func runSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ExitOnError)
	limit := fs.Int("limit", 5, "maximum results")
	domain := fs.String("domain", "", "only this domain")
	typ := fs.String("type", "", "only this type")
	hist := fs.Bool("history", false, "include superseded lessons")
	fs.Parse(reorder(args))
	q := strings.Join(fs.Args(), " ")
	if q == "" {
		return fmt.Errorf("usage: tm search <query>")
	}
	a, err := load()
	if err != nil {
		return err
	}
	res := a.Search(search.Options{Query: q, Limit: *limit, Domain: *domain, Type: *typ, IncludeHistory: *hist})
	fmt.Println(app.FormatResults(q, res))
	return nil
}

// reorder moves flags ahead of positional words, because the flag package
// stops parsing at the first non-flag argument. That lets users type flags
// anywhere, as in `tm search fix login --limit 3`. A flag without "=" takes
// the next argument as its value, except --history, which is boolean.
func reorder(args []string) []string {
	var flags, words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && a != "--history" && a != "-history" && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		words = append(words, a)
	}
	return append(flags, words...)
}

// runRead implements `tm read <id>`, which prints one lesson in full.
func runRead(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: tm read <id>")
	}
	a, err := load()
	if err != nil {
		return err
	}
	text, err := a.Read(args[0])
	if err != nil {
		return err
	}
	fmt.Print(text)
	return nil
}

// runLint implements `tm lint [--strict]`. It prints every issue and fails
// if any is an error, so CI can block a pull request with a bad note.
// --strict turns overdue reviews from warnings into errors.
func runLint(args []string) error {
	fs := flag.NewFlagSet("lint", flag.ExitOnError)
	strict := fs.Bool("strict", false, "treat overdue reviews as errors")
	fs.Parse(args)
	a, err := load()
	if err != nil {
		return err
	}
	issues := a.Lint(*strict)
	errs := 0
	for _, i := range issues {
		fmt.Println(i)
		if i.Severity == "error" {
			errs++
		}
	}
	if errs > 0 {
		return fmt.Errorf("%d error(s)", errs)
	}
	fmt.Printf("ok: %d warning(s)\n", len(issues))
	return nil
}

// runStats implements `tm stats`: a table of how often each lesson was
// surfaced, read and rated, so the team can see which lessons earn their keep.
func runStats() error {
	a, err := load()
	if err != nil {
		return err
	}
	stats, err := a.Usage.Stats()
	if err != nil {
		return err
	}
	if len(stats) == 0 {
		fmt.Println("No usage recorded yet.")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NOTE\tSURFACED\tREAD\tHELPED\tDIDN'T\tLAST USED")
	for _, s := range stats {
		fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%d\t%s\n", s.NoteID, s.Hits, s.Reads, s.Helpful, s.Unhelpful, s.LastUsed.Local().Format(time.DateOnly))
	}
	return w.Flush()
}
