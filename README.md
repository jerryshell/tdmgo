# TDM Go

Twitch Drops miner written in Go, with a web interface. It never downloads the
video: it sends the playlist requests that Twitch counts as watching, then
claims the drops Twitch grants.

A rewrite of [DevilXD/TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner)
on [Laravel for Go](https://laravel.com/go/docs), with Inertia, React, SQLite
and [pm2](https://pm2.keymetrics.io).

| Dashboard | Inventory | Phone |
| --- | --- | --- |
| ![Dashboard](docs/screenshot-dashboard.png) | ![Inventory](docs/screenshot-inventory.png) | ![Dashboard on a phone](docs/screenshot-mobile.png) |

## Compared with the Python miner

[TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner) is a desktop
application: it opens a window, needs Python and a graphical session, and keeps
one account per copy.

TDM Go is built for the machine that has no screen.

| | TwitchDropsMiner | TDM Go |
| --- | --- | --- |
| Interface | Desktop window | A web page, on a phone too |
| Needs a display | Yes | No. It serves a web page |
| Install | Python, dependencies, GUI toolchain | One binary and a SQLite file |
| Several accounts | One per copy | All of them in one process |
| Reach it from elsewhere | Screen sharing | A reverse proxy, with tokens |
| Memory | A Python process and a GUI | About 40 MB, measured while mining |

The memory row matters when you pick a small server: the miner is one Go
process, so it runs comfortably on 512 MB.

## Releases

A tag is a release. Pushing `v1.2.3` builds five binaries and attaches them to
a GitHub Release: Linux amd64, Linux arm64, macOS Intel, macOS on Apple
silicon, and Windows amd64.

Each archive holds the binary, the built interface in `public/`, `.env.example`,
the README and the licence. Unpack it and start the binary. The first start
creates what it needs.

## What it does

- Signs in with the Twitch device-code flow, so no password reaches the server.
- Ranks campaigns by end time or by lowest availability, and mines only the
  games in your priority list when you ask for that.
- Watches a live channel per campaign and claims drops as Twitch issues them.
- Runs several accounts at once, each with its own jar, settings and engine.
- Shows progress, channels, claims and logs on a phone, in English or
  Simplified Chinese.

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
| `Linux aarch64` | `tdmgo_vX.Y.Z_linux_arm64.tar.gz` |
| `Darwin x86_64` | `tdmgo_vX.Y.Z_darwin_amd64.tar.gz` |
| `Darwin arm64` | `tdmgo_vX.Y.Z_darwin_arm64.tar.gz` |
| Windows | `tdmgo_vX.Y.Z_windows_amd64.zip` |

The `aarch64` row covers a Raspberry Pi 4 or 5 that runs a 64-bit system. The
name states the architecture the binary was built for, and one built for
another architecture does not run. A 32-bit Linux, such as `armv7l` or `i686`,
has no archive: a dependency does not build with 32-bit integers. Use a 64-bit
system.

There is nothing to configure first. The first start creates
`storage/database.sqlite`, writes the application key to `storage/app.key`, and
applies the schema. A later release applies its own migrations on restart. Open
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

`GET /up` answers health checks. Start pm2 from the folder that holds the
binary.

### Reach it from another machine

The miner listens on `127.0.0.1` until you say otherwise, so only the machine
it runs on can open it. To open it from a phone or another computer on the same
network:

1. Find the address of the machine:

   ```bash
   hostname -I          # Linux, the first address is the one you want
   ipconfig             # Windows
   ```

2. Open `.env` beside the binary, and set both values:

   ```bash
   SERVER_HOST=0.0.0.0
   APP_URL=http://192.0.2.10:8000     # the address from step 1, not 0.0.0.0
   ```

3. Allow the port through the firewall, if one runs:

   ```bash
   sudo ufw allow 8000/tcp            # Debian, Ubuntu
   sudo firewall-cmd --add-port=8000/tcp --permanent && sudo firewall-cmd --reload   # Fedora, RHEL
   ```

4. Restart, because the process reads `.env` at start:

   ```bash
   pm2 restart tdmgo
   ```

5. Open `http://192.0.2.10:8000` from the other device.

`SERVER_HOST` is the address to listen on and `APP_URL` is the address you
open. They are not the same value. A wrong `APP_URL` answers `400 The host ...
isn't trusted` on every page.

Anyone who can reach the port can open the miner until you create an access
token. Create one under Settings, Access, before the network is untrusted.

To put the miner behind a reverse proxy, follow
[deploy/1panel.md](deploy/1panel.md). The short version: the public name goes in
`APP_URL`, and the proxy must pass `X-Forwarded-Proto` and must not buffer the
log stream.

## Develop it

Needs Go 1.27+ and Node.js 22.18+, 24.11+ or 26+, the versions Vite supports.
No display server and no Docker image are needed.

```bash
git clone git@github.com:jerryshell/tdmgo.git
cd tdmgo
npm ci
npm run build          # or: npm run dev, which serves assets instead
go run . serve
```

A checkout starts the same way as a release: the database, the key and the
schema appear on the first run. Run `go run . migrate` when you want to see the
migrations report.

Before a commit, in this order:

| Command | What it checks |
| --- | --- |
| `npm run check` | Format, lint and type errors; `npm run check:fix` applies what it can |
| `go vet ./...` | Go vet across every package |
| `gofmt -w .` | Go formatting |
| `go test -race ./...` | The whole suite |
| `npm run screenshots` | Rebuilds `docs/` for a change the screenshots show |

`make build`, `make migrate` and `make run` wrap the common steps. The rules the
code follows, and why, are in
[AGENTS.md](https://github.com/jerryshell/tdmgo/blob/main/AGENTS.md). It stays
in the repository, so a release archive does not carry it.

## Access

By default the miner lets in anyone who can reach it. That is fine on
localhost and wrong on a domain. Open Settings, then Access, and create a
token.

The first token is always an admin token, and it signs in the browser that
created it. From then on, every request needs a token, from any address.

Create that first token from the machine the miner runs on, or from its own
network. An instance with no token answers anyone, so it hands the admin role
to the first stranger who asks. The guard therefore refuses the first token
from any other address. Behind a proxy, add the proxy to `TRUSTED_PROXIES` so
the guard sees your own address, not the proxy's.

| Role | Can do |
| --- | --- |
| Admin | Everything: start, stop, sign in to Twitch, change every setting, issue tokens |
| Guest | Read every page. Change nothing |

A token starts with `tdmgo_admin_` or `tdmgo_guest_`, so the role shows at a
glance. Only an admin can read the list of tokens. A double click selects the
whole text. Paste it on the sign-in page, or send it as
`Authorization: Bearer <token>` from a script.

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
point `logpath` at the miner's log, and reload fail2ban. The miner answers 429
for ten minutes after six refusals from one address. A fail2ban ban can last
longer.

Refusals reach the process log, and that is the file the jail reads: pm2 keeps
it in `~/.pm2/logs/tdmgo-error.log`.

Behind a reverse proxy the miner reads the client address from
`CF-Connecting-IP`, then `X-Forwarded-For`, then `X-Real-IP`. It trusts those
headers only when the peer is local or on a private network. With Cloudflare in
front, the first header names the client and `X-Real-IP` holds the edge. Keep
the miner reachable only through the proxy, and make sure the proxy sets those
headers.

## Settings

| Scope | Settings |
| --- | --- |
| Every account | language, proxy, stream quality, refresh interval |
| One account | ranking mode, priority list, excluded games, badge and emote campaigns, available-drops check |

## Data

The SQLite database at `storage/database.sqlite` holds every cookie jar. Its
file mode is `0600`, and every start tightens it again.

A cookie jar grants full access to a Twitch account. Never share the database
file or a jar. If a jar leaks, sign the account out in the miner, which revokes
the token. A token never reaches a log line, and `GET /api/diagnostics` reports
the jar size and the miner state, never its contents.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `SERVER_HOST` | `127.0.0.1` | Address to listen on; `0.0.0.0` accepts other machines |
| `SERVER_PORT` | `8000` | HTTP port |
| `APP_URL` | `http://localhost:8000` | The address you open; another host gets `400` |
| `DATABASE_URL` | `sqlite:storage/database.sqlite` | Database file |
| `TDMGO_PROXY` | empty | Proxy for Twitch traffic until Settings holds one |
| `TRUSTED_PROXIES` | loopback and private ranges | Peers whose `X-Forwarded-*` headers name the client |
| `APP_ENV`, `APP_DEBUG` | `local`, `true` | Use `production` and `false` on a server |

## API

Every endpoint returns JSON under `/api`. Reads and miner actions accept
`?account=ID` and fall back to the default account. Accounts are their own
resource at `/api/accounts`. Start at `/api/status`.

## Troubleshooting

- `400 The host ... isn't trusted`: set `APP_URL` to the address you open.
- `403 create the first token from the machine that runs the miner`: no token
  exists yet, and the request came from another address. Create it from the
  machine itself, or list your proxy in `TRUSTED_PROXIES`.
- Nothing answers from another machine: the server listens on `127.0.0.1` until
  `SERVER_HOST=0.0.0.0` is set in `.env`, and the port must be open in the
  firewall. Restart after the change.
- `logged_out`: the token expired or was revoked. Sign in again.
- `idle` with "no live channel found": no channel streams that game now. The
  miner retries on the next refresh.
- `error`: Twitch is unreachable. The miner backs off and retries on its own.
- `Syntax error: ")" unexpected` from the binary: the archive is for another
  architecture. Compare `uname -m` with the table above. Stop the wrong process
  with `pm2 delete tdmgo` before starting the right one, or pm2 keeps the old
  path.
- Otherwise: attach `/api/diagnostics` and the Logs page to a bug report.

Miner rules, architecture and invariants live in
[AGENTS.md](https://github.com/jerryshell/tdmgo/blob/main/AGENTS.md).

Released under the [MIT License](LICENSE) © 2026 Jerry.
