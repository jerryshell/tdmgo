# TDM Go

Twitch Drops miner in Go, with a web interface. It never downloads video. It
sends the playlist requests that Twitch counts as watching, then claims the
drops it earns.

A rewrite of [DevilXD/TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner)
on [Laravel for Go](https://laravel.com/go/docs), with Inertia, React, SQLite
and [pm2](https://pm2.keymetrics.io).

| Dashboard | Inventory | Phone |
| --- | --- | --- |
| ![Dashboard](docs/screenshot-dashboard.png) | ![Inventory](docs/screenshot-inventory.png) | ![Dashboard on a phone](docs/screenshot-mobile.png) |

## Compared with the Python miner

[TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner) is a desktop
application: it opens a window, wants a Python install and a graphical session,
and keeps one account per copy.

TDM Go is built for the machine that has no screen.

| | TwitchDropsMiner | TDM Go |
| --- | --- | --- |
| Interface | Desktop window | A web page, on a phone too |
| Needs a display | Yes | No. It answers HTTP and nothing else |
| Install | Python, dependencies, GUI toolchain | One binary and a SQLite file |
| Several accounts | One per copy | All of them in one process |
| Reach it from elsewhere | Screen sharing | A reverse proxy, with tokens |
| Memory | A Python process and a GUI | About 40 MB, measured while mining |

The last row is the one worth knowing before you pick a small server: this
miner is a single Go process, so a 512 MB instance runs it with room to spare,
next to whatever else lives there.

## Releases

A tag is a release. Pushing `v1.2.3` builds five binaries (Linux amd64 and arm64,
macOS Intel and Apple silicon, Windows amd64) and attaches them to a GitHub
Release with notes taken from the commits.

Each archive holds the binary, the built interface in `public/`, `.env.example`,
the README and the licence. Unpack it, keep `public/` beside the binary, and run
the binary: the first start creates what it needs.

## What it does

- Signs in with the Twitch device-code flow, so no password reaches the server.
- Ranks campaigns by end time or by lowest availability, and can mine only the
  games in your priority list.
- Watches a live channel per campaign and claims drops as Twitch issues them.
- Runs several accounts at once, each with its own jar, settings and engine.
- Shows progress, channels, claims and logs in English or Simplified Chinese,
  on a phone.

## Run it

Download the archive for your platform from the
[latest release](https://github.com/jerryshell/tdmgo/releases/latest), unpack
it, and start it:

```bash
./tdmgo serve                # http://localhost:8000
./tdmgo serve --port 9000    # another port
```

`uname -sm` prints the system and the architecture, which together name the
archive:

| `uname -sm` | Archive |
| --- | --- |
| `Linux x86_64` | `tdmgo_vX.Y.Z_linux_amd64.tar.gz` |
| `Linux aarch64` | `tdmgo_vX.Y.Z_linux_arm64.tar.gz` (a Raspberry Pi 4 or 5 with a 64-bit system) |
| `Darwin x86_64` | `tdmgo_vX.Y.Z_darwin_amd64.tar.gz` |
| `Darwin arm64` | `tdmgo_vX.Y.Z_darwin_arm64.tar.gz` |
| Windows | `tdmgo_vX.Y.Z_windows_amd64.zip` |

The architecture in the name is the one the binary was built for, and running
one built for another fails. A 32-bit Linux (`armv7l`, `i686`) has no archive: a
dependency does not build with 32-bit integers. Use a 64-bit system.

There is nothing to configure first. The first start creates
`storage/database.sqlite`, writes the application key to `storage/app.key`, and
applies the schema; a later release applies its own migrations on restart. Open
<http://localhost:8000>, add an account on the Accounts page, and sign in.

Keep `public/` beside the binary: the interface is served from disk, not from
the executable. `.env.example` lists every setting, and you need it only to
change one.

To keep it running:

```bash
pm2 start ecosystem.config.cjs   # port 8000
pm2 save
pm2 startup
```

`GET /up` answers health checks. From another machine, set
`SERVER_HOST=0.0.0.0` and put that address in `APP_URL`. Start pm2 from the
folder that holds the binary.

To put the miner behind a reverse proxy, follow
[deploy/1panel.md](deploy/1panel.md). The short version: the public name goes in
`APP_URL`, and the proxy must pass `X-Forwarded-Proto` and must not buffer the
log stream.

## Develop it

Needs Go 1.27+ and Node.js 22.18+, 24.11+, or 26+. No display server, no Docker
image.

```bash
git clone git@github.com:jerryshell/tdmgo.git
cd tdmgo
npm ci
npm run build          # or: npm run dev, which serves assets instead
go run . serve
```

A source checkout needs the same first start as a release: the database, the
key and the schema appear by themselves. `go run . migrate` is there when you
want to see the migrations report.

Before a commit, in this order:

| Command | It answers |
| --- | --- |
| `npm run check` | Format, lint and type errors; `npm run check:fix` applies what it can |
| `go vet ./...` | Go vet across every package |
| `gofmt -w .` | Go formatting |
| `go test -race ./...` | The whole suite |
| `npm run screenshots` | Rebuilds `docs/` for a change the screenshots show |

`make build`, `make migrate` and `make run` wrap the common steps. The rules the
code follows, and why, are in
[AGENTS.md](https://github.com/jerryshell/tdmgo/blob/main/AGENTS.md); it stays
in the repository, so a release archive does not carry it.

## Access

By default the miner answers anyone who can reach it. That is fine on
localhost and wrong on a domain. Open Settings, then Access, and create a
token.

The first token is always an admin token, and it signs the browser that
created it in. Every later request needs a token, whatever the address.

| Role | Can do |
| --- | --- |
| Admin | Everything: start, stop, sign in to Twitch, change every setting, issue tokens |
| Guest | Read every page. Change nothing |

A token starts with `tdmgo_admin_` or `tdmgo_guest_`, so the role shows at a
glance. Copy it when it appears: only a digest is stored, and the text is never
shown again. A double click selects the whole token. Paste it on the page the
miner sends you to, or send it as `Authorization: Bearer <token>` from a script.

Anyone without a valid token gets 401 on `/api/*` and a redirect to `/access`.
A guest sending a change gets 403.

### fail2ban

The miner writes one line per refusal to its log, and the log is what fail2ban
reads:

```
access denied ip=203.0.113.7 reason=invalid path=/api/status
access blocked ip=203.0.113.7 failures=7
```

`deploy/fail2ban/` holds a filter and a jail that match those lines. Copy them,
point `logpath` at the miner's log, and reload fail2ban. The miner already
answers 429 for ten minutes after six refusals from one address. The ban
outlives that window.

Refusals reach the process log, which is the file the jail reads: pm2 keeps it
in `~/.pm2/logs/tdmgo-error.log`.

Behind a reverse proxy the miner takes the client address from
`CF-Connecting-IP`, then `X-Forwarded-For`, then `X-Real-IP`, and only when the
peer is local or on a private network. With Cloudflare in front, that first
header is the one that names the person; `X-Real-IP` holds the edge address.
Keep the miner reachable only through the proxy, and let the proxy set those
headers.

## Settings

| Scope | Settings |
| --- | --- |
| Every account | language, proxy, stream quality, refresh interval |
| One account | ranking mode, priority list, excluded games, badge and emote campaigns, available-drops check |

## Data

The SQLite database at `storage/database.sqlite` holds every cookie jar. The
migration sets the file mode to `0600`, and every start tightens it again.

A cookie jar grants full access to a Twitch account. Never share the database
file or a jar. Rotate the token in Twitch settings if one leaks. The token never
reaches a log line, and `GET /api/diagnostics` reports the jar size and the
miner state, never the jar contents.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `SERVER_PORT` | `8000` | HTTP port |
| `APP_URL` | `http://localhost:8000` | Address you open; other hosts get `400` |
| `DATABASE_URL` | `sqlite:storage/database.sqlite` | Database file |
| `TDMGO_PROXY` | empty | Proxy for Twitch traffic until Settings holds one |
| `APP_ENV`, `APP_DEBUG` | `local`, `true` | Set `production` and `false` on a server |

## API

Every endpoint returns JSON under `/api`. Reads and miner actions accept
`?account=ID` and default to the default account. Accounts are their own
resource at `/api/accounts`. Start at `/api/status`.

## Troubleshooting

- `400 The host ... isn't trusted`: set `APP_URL` to the address you open.
- `logged_out`: the token expired or was revoked. Sign in again.
- `idle` with "no live channel found": no channel streams that game now. The
  miner retries on the next refresh.
- `error`: Twitch is unreachable. The miner backs off and retries on its own.
- `Syntax error: ")" unexpected` from the binary: the archive is for another
  architecture. Compare `uname -m` with the table above. Stop the wrong process
  with `pm2 delete tdmgo` before starting the right one, or pm2 keeps the old
  path.
- Otherwise: start a bug report from `/api/diagnostics` and the Logs page.

Miner rules, architecture and invariants live in
[AGENTS.md](https://github.com/jerryshell/tdmgo/blob/main/AGENTS.md).

Released under the [MIT License](LICENSE) © 2026 Jerry.
