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
the README and the licence. Unpack it, copy `.env.example` to `.env`, run
`./tdmgo key:generate`, `./tdmgo migrate`, then `./tdmgo serve`. Keep `public/`
beside the binary: the interface is served from disk, not from the executable.

## What it does

- Signs in with the Twitch device-code flow, so no password reaches the server.
- Ranks campaigns by end time or by lowest availability, and can mine only the
  games in your priority list.
- Watches a live channel per campaign and claims drops as Twitch issues them.
- Runs several accounts at once, each with its own jar, settings and engine.
- Shows progress, channels, claims and logs in English or Simplified Chinese,
  on a phone.

## Install

Needs Go 1.27+ and Node.js 22.18+, 24.11+, or 26+ to build. It needs no
display server and no Docker image.

```bash
git clone git@github.com:jerryshell/tdmgo.git
cd tdmgo
cp .env.example .env
go run . key:generate
npm ci
npm run build
go build -o tdmgo .
./tdmgo migrate
```

`make build`, `make migrate` and `make run` wrap parts of this list.

## Accounts and sign in

Add an account on the Accounts page, then open Settings for it.

- Log in with Twitch starts the device-code flow. The page shows a code to
  enter on Twitch, and the miner signs in. Twitch issues this grant to its
  public clients, so the login asks as the mobile web client.
- Paste a cookie jar, or drop a jar file. The browser sends the text, so the
  server reads no jar from disk.

The miner checks a new jar against Twitch before it replaces a working one. Sign
out revokes the token and deletes the jar.

The default account is the one the interface opens. Deleting it promotes the
oldest remaining account. Deleting any account stops its engine and removes its
jar, settings and claims. With no account left, every page points to Accounts.

Several accounts share one IP address, which multiplies the Twitch traffic.
Twitch's terms do not promise that watch time for several accounts from one
machine is allowed. Set a proxy in Settings if you accept the risk.

## Run

```bash
./tdmgo serve                    # 127.0.0.1:8000
./tdmgo serve --port 9000        # another port
pm2 start ecosystem.config.cjs   # or as a pm2 service, port 8000
pm2 save
```

Open <http://localhost:8000>. `GET /up` answers health checks. From another
machine, set `SERVER_HOST=0.0.0.0` and put that address in `APP_URL`. Keep `.env`
and `public/build` beside the binary. Start pm2 from this folder.

To put the miner behind 1Panel or any reverse proxy, follow
[deploy/1panel.md](deploy/1panel.md). The short version: the public name goes in
`APP_URL`, and the proxy must pass `X-Forwarded-Proto` and must not buffer the
log stream.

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
- Otherwise: start a bug report from `/api/diagnostics` and the Logs page.

Miner rules, architecture and invariants live in [AGENTS.md](AGENTS.md).

Released under the [MIT License](LICENSE) © 2026 Jerry.
