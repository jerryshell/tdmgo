package commands

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/routing"

	"app/handlers/api"
	"app/internal/access"
	"app/routes"
	"app/services"
)

// LLMsTxt prints the project for an AI assistant: this install's facts, the
// README's own words, and the routes the server registers.
//
// It holds no copy of those facts. The install facts come from the config, the
// prose comes from `README.md` beside the binary, and the API list comes from
// `routes/api.go` through a throwaway router.
type LLMsTxt struct{}

func (*LLMsTxt) Name() string { return "llmstxt" }

func (*LLMsTxt) Description() string {
	return "Print this project for an AI assistant: run it, update it, extend it"
}

func (*LLMsTxt) Run(ctx context.Context, c *console.Console) error {
	c.Line(document(ctx, config.From(ctx)))

	return nil
}

// document builds the text the command prints.
func document(ctx context.Context, cfg *config.Config) string {
	var out strings.Builder

	out.WriteString("# TDM Go\n\n")
	out.WriteString("> Twitch Drops miner written in Go, with a web interface. One process and one SQLite file. ")
	out.WriteString("It never downloads video: it sends the playlist requests Twitch counts as watching, then claims the drops Twitch grants.\n\n")
	out.WriteString("This text is a view, not a copy. The install facts are read from the running config, ")
	out.WriteString("the prose is `README.md` beside the binary, and the API list is the routes this server registers.\n\n")

	out.WriteString("## This install\n\n")
	for _, row := range [][2]string{
		{"Version", api.Version()},
		{"Platform", runtime.GOOS + "/" + runtime.GOARCH},
		{"Base path", basePath(cfg.App.BasePath)},
		{"Listens on", fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)},
		{"Address you open", cfg.App.URL},
		{"Database", cfg.Database.URL},
		{"Key file", "storage/app.key, mode 0600"},
		{"Sign-in", signIn(ctx)},
		{"Accounts", accountList(ctx)},
	} {
		out.WriteString("- " + row[0] + ": " + row[1] + "\n")
	}
	out.WriteString("\n`storage/` holds the database and the key. Move it with the binary, and never commit it: a Twitch token and the access tokens live there.\n\n")

	// The prose below is the README's own text, so it cannot drift from what a
	// person reads.
	prose := readmeSections(filepath.Join(cfg.App.BasePath, "README.md"))
	// "## Run it" carries its own "### Upgrade" and "### Reach it" sections,
	// so they are printed once, in the place a reader expects them.
	for _, section := range []struct{ heading, title string }{
		{"## Run it", "## Run it"},
		{"## Configuration", "## Configure"},
		{"## Access", "## Access"},
		{"## Develop it", "## Work on the code"},
	} {
		out.WriteString(section.title + "\n\n")

		if text := prose[section.heading]; text != "" {
			out.WriteString(text + "\n\n")

			continue
		}

		out.WriteString("README.md is not beside this binary. The project lives at https://github.com/jerryshell/tdmgo\n\n")
	}

	out.WriteString("## API\n\n")
	out.WriteString("Every endpoint answers JSON under `/api`. Reads and miner actions take `?account=ID` and fall back to the default account. ")
	out.WriteString("A browser request without a token is redirected to `/access`; a script gets 401.\n\n")
	for _, route := range apiRoutes(cfg) {
		out.WriteString("- `" + route + "`\n")
	}

	out.WriteString("\n## Logs and diagnostics\n\n")
	out.WriteString("- `GET /up` answers `200` once the process serves, without a token.\n")
	out.WriteString("- `GET /api/diagnostics` reports the build, the miner state, and whether the account is signed in, never the token.\n")
	out.WriteString("- `GET /api/logs?account=0` reads the system stream, which holds boot facts, account changes, and failed requests.\n")
	out.WriteString("- `GET /api/logs/stream?account=ID` streams one account's lines as server-sent events.\n\n")

	out.WriteString("## Links\n\n")
	out.WriteString("- README: https://github.com/jerryshell/tdmgo#readme\n")
	out.WriteString("- Rules for changing the code: https://github.com/jerryshell/tdmgo/blob/main/AGENTS.md\n")
	out.WriteString("- Releases: https://github.com/jerryshell/tdmgo/releases\n")
	out.WriteString("- Reverse proxy guide: https://github.com/jerryshell/tdmgo/blob/main/deploy/1panel.md\n")

	return strings.TrimRight(out.String(), "\n") + "\n"
}

// readmeSections returns the text under each heading of a Markdown file,
// including its subsections, ending at the next heading of the same or a
// higher level.
func readmeSections(path string) map[string]string {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	sections := map[string]string{}
	lines := strings.Split(string(contents), "\n")

	for i, line := range lines {
		level, heading, ok := headingOf(line)
		if !ok {
			continue
		}

		var body []string
		for _, next := range lines[i+1:] {
			if nextLevel, _, isHeading := headingOf(next); isHeading && nextLevel <= level {
				break
			}

			body = append(body, next)
		}

		sections[heading] = strings.TrimSpace(strings.Join(body, "\n"))
	}

	return sections
}

// headingOf reads a Markdown heading line, such as "## Run it".
func headingOf(line string) (level int, heading string, ok bool) {
	trimmed := strings.TrimRight(line, " ")
	hashes := 0
	for hashes < len(trimmed) && trimmed[hashes] == '#' {
		hashes++
	}

	if hashes == 0 || hashes > 6 || hashes >= len(trimmed) || trimmed[hashes] != ' ' {
		return 0, "", false
	}

	return hashes, trimmed, true
}

// signIn reports whether a token is required.
func signIn(ctx context.Context) string {
	if !access.Any(ctx) {
		return "open: anyone who reaches the miner can change it"
	}

	return "a token is required"
}

// accountList names the accounts this install holds.
func accountList(ctx context.Context) string {
	accounts, err := services.From(ctx).Miner.Accounts(ctx)
	if err != nil || len(accounts) == 0 {
		return "none yet; add one on the Accounts page"
	}

	names := make([]string, 0, len(accounts))
	for _, account := range accounts {
		names = append(names, account.Name)
	}

	return strings.Join(names, ", ")
}

// apiRoutes reads the routes the server registers, so the list cannot drift
// from `routes/api.go`.
func apiRoutes(cfg *config.Config) []string {
	// The framework mounts these under /api, so the same prefix is used here.
	router := routing.New().Prefix("/api")
	routes.API(router, cfg)

	seen := map[string]bool{}
	var listed []string

	for _, route := range router.Routes() {
		if !strings.HasPrefix(route.URI, "/api") {
			continue
		}

		methods := make([]string, 0, len(route.Methods))
		for _, method := range route.Methods {
			if method == "HEAD" {
				continue
			}

			methods = append(methods, method)
		}

		sort.Strings(methods)
		line := strings.Join(methods, "|") + " " + route.URI
		if seen[line] {
			continue
		}

		seen[line] = true
		listed = append(listed, line)
	}

	sort.SliceStable(listed, func(i, j int) bool { return listed[i] < listed[j] })

	return listed
}

// basePath keeps a relative base path readable in a document.
func basePath(path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}

	return path + " (relative to the working directory)"
}
