package bootstrap

import (
	"context"
	"fmt"
	neturl "net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/urls"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/handlers/api"
	"app/handlers/gate"
	"app/internal/access"
	"app/internal/compress"
	"app/internal/csrf"
	"app/internal/httplog"
	"app/internal/security"
	"app/jobs"
	"app/listeners"
	"app/miner"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

// apiRequestsPerMinute is how often one client may call the JSON API. A page
// load costs a handful of calls and the open tab polls twelve a minute, so the
// limit is far above what the interface needs and still bounds a runaway one.
const apiRequestsPerMinute = 120

func Options() laravel.Options {
	return laravel.Options{
		// An unpacked release has no .env: the database and the key live in
		// storage/ beside the binary, created on the first run.
		Configure: configure,
		Routes: laravel.Routes{
			Web:    routes.Web,
			API:    routes.API,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// The framework strips the forwarded headers from a peer that is
			// not in this list, so both it and the guard read the client
			// address from the same trust decision.
			m.TrustedProxies = access.TrustedProxies()

			// An install with no APP_URL answers whatever address the operator
			// opens, such as the LAN address of the machine. A named address
			// narrows this to itself, its subdomains, and loopback.
			hosts := []string{"*"}
			if cfg.App.URL != DefaultAppURL(cfg.Server.Port) {
				name := strings.TrimPrefix(strings.TrimPrefix(cfg.App.URL, "http://"), "https://")
				if host, _, ok := strings.Cut(name, ":"); ok {
					name = host
				}

				hosts = []string{"localhost", "127.0.0.1", "::1", name, "*." + name}
			}

			m.Replace(middleware.TrustHosts{Hosts: hosts})

			// The interface polls its own JSON API, so a loop in one tab is
			// the traffic this install sees most. One limit per client keeps
			// that loop from crowding out the tab someone is reading. The
			// counts live in the process, which is the whole install.
			m.API.Append(middleware.ThrottlePerMinute(apiRequestsPerMinute))

			// JSON pages are polled and large, so gzip them for every route.
			m.Global.Append(compress.Middleware{})

			// The guard runs before anything else answers: a request without a
			// valid token never reaches a handler.
			m.Global.Append(access.Middleware{})
			m.Global.Append(csrf.Middleware{})
			m.Global.Append(httplog.Middleware{})
			m.Global.Append(security.Middleware{})

			// The access cookie carries the digest of a token, and the guard
			// reads it before the web stack runs, so it stays plain: encrypting
			// it would hand the guard a value it cannot compare.
			// All three are plain on purpose: the guard reads the access cookie
			// before the web stack runs, the sign-in page's language is written
			// by a script that has no key, and the colour scheme is written by a
			// script that has no key either. A cookie this middleware cannot
			// decrypt is dropped from the request, so a plain one it does not
			// know arrives as no cookie at all.
			m.Web.Replace(middleware.EncryptCookies{Except: []string{
				access.CookieName,
				gate.LanguageCookie,
				gate.ColorSchemeCookie,
			}})

			m.Web.Append(auth.Session[models.User]{})

			// The root view names the page's language on the html element, so a
			// screen reader and the browser's font fallback both read it. The
			// value has to be on the request before inertia renders the page.
			m.Web.Append(web.MiddlewareFunc(shareLanguage))
			m.Web.Append(web.MiddlewareFunc(shareColorScheme))

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: func(env *config.Env, app *laravel.App) any {
			// A release has no deploy step, so the binary migrates before it
			// serves. A command keeps its own job: `migrate` still works.
			migrateBeforeServing(app)

			return laravel.BuildServices(services.New)(env, app)
		},

		Ticks: []laravel.Tick{
			{
				Name:        "miner-run",
				Every:       time.Hour,
				Immediately: true,
				Run:         runMiner,
			},
		},
	}
}

// runMiner starts the mining engine and keeps it running. The tick returns
// at once; the engine owns its own goroutine and stops when the process ends.
func runMiner(ctx context.Context) error {
	// A token whose text this key cannot read cannot be handed out again, so it
	// is revoked at boot and replaced, never carried along.
	if revoked, ok := access.PurgeUnreadable(ctx); ok {
		services.From(ctx).Miner.SystemLog().Warn(
			"%d access token(s) revoked: their text cannot be read with this key; create a new one",
			revoked,
		)
	}

	// An open miner is the one state anyone who reaches it can take over, so the
	// log says so at every boot.
	if !access.Any(ctx) {
		services.From(ctx).Miner.SystemLog().Warn(
			"the miner is open: no access token exists, so anyone who reaches %s:%d can change it; open Access and create one",
			config.From(ctx).Server.Host, config.From(ctx).Server.Port)
	}

	services.From(ctx).Miner.SystemLog().Info("TDM Go %s", api.Version())

	services.From(ctx).Miner.Start(ctx)

	// The mining loops outlive the server's own shutdown, so the signal that
	// ends the process is watched here. A shutdown tick cannot do this job: it
	// runs on its interval too, and stopping the miner there would end mining
	// by accident.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go services.From(ctx).Miner.StopOnSignal(signals)

	return nil
}

// pageLanguage is the interface language of one request. A reader's own choice,
// kept in a cookie, wins over the stored setting: it needs no permission and it
// follows the person, not the account. The rule is here once, so the page prop
// and the html element cannot disagree.
func pageLanguage(r *web.Request) string {
	language := services.From(r).Miner.Language(r)
	if cookie, err := r.Cookie(gate.LanguageCookie); err == nil && miner.KnownLanguage(cookie.Value) {
		language = cookie.Value
	}

	return language
}

// shareLanguage puts the language on the request, where the root view reads it
// for the html element's lang attribute. The value has to be there before
// inertia renders the page.
func shareLanguage(r *web.Request, next web.Next) *web.Response {
	return next(view.Share(r, "lang", pageLanguage(r)))
}

// colorSchemes are the three choices the interface offers. The value travels
// to the html element and the stylesheet in resources/css/app.css, which reads
// it as `data-color-scheme`.
const (
	schemeLight  = "light"
	schemeDark   = "dark"
	schemeSystem = "system"
)

// pageColorScheme is the scheme of one request. A cookie carries the reader's
// choice, so the server writes it before the page is drawn and a reader who
// picked dark never sees a light frame while the scripts load. A value the
// cookie cannot hold falls back to `system`, which the browser resolves.
func pageColorScheme(r *web.Request) string {
	cookie, err := r.Cookie(gate.ColorSchemeCookie)
	if err != nil {
		return schemeSystem
	}

	switch cookie.Value {
	case schemeLight, schemeDark, schemeSystem:
		return cookie.Value
	default:
		return schemeSystem
	}
}

// shareColorScheme puts the scheme on the request for the html element and on
// every page as a prop, so the switch draws the current choice.
func shareColorScheme(r *web.Request, next web.Next) *web.Response {
	return next(view.Share(r, "color_scheme", pageColorScheme(r)))
}

func share(r *web.Request) (inertia.Props, error) {
	service := services.From(r).Miner

	// The language is shared with every page, so the interface can translate
	// without each handler passing it along.
	language := pageLanguage(r)

	links, err := pageLinks(r)
	if err != nil {
		return nil, err
	}

	// The account summaries feed the switcher and the dashboard strip.
	return inertia.Props{
		"twitch_login_url": miner.TwitchLoginURL(),
		"name":             config.From(r).App.Name,
		"access":           access.Shared(r),
		"status":           r.Session().Get("status"),
		"language":         language,
		"color_scheme":     pageColorScheme(r),
		"links":            links,
		"version":          api.Version(),
		"accounts":         service.Overview(r),
	}, nil
}

// pageNames lists the pages the interface links to. A link names its route, so
// a path lives in routes/web.go alone.
var pageNames = []string{"dashboard", "inventory", "games", "logs", "settings", "accounts", "access"}

// pageLinks is the address of each page, as a path: the browser may reach this
// install by any address its proxy reports, so an absolute URL built from
// APP_URL would send a reader to another host.
func pageLinks(r *web.Request) (map[string]string, error) {
	links := make(map[string]string, len(pageNames))

	for _, name := range pageNames {
		address, err := urls.Route(r, name)
		if err != nil {
			return nil, fmt.Errorf("page link %s: %w", name, err)
		}

		parsed, err := neturl.Parse(address)
		if err != nil {
			return nil, fmt.Errorf("page link %s: %w", name, err)
		}

		// A route at the root parses as an address with no path, and the
		// browser reads an empty href as this page again.
		links[name] = parsed.Path
		if links[name] == "" {
			links[name] = "/"
		}
	}

	return links, nil
}
