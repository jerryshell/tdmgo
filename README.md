# TDM Go

Twitch Drops miner written in Go, with a web interface. It never downloads the video: it sends the playlist requests that Twitch counts as watching, then claims the drops Twitch grants.

A rewrite of [DevilXD/TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner) on [Laravel for Go](https://laravel.com/go/docs), with Inertia, React, SQLite and [pm2](https://pm2.keymetrics.io).

| Dashboard | Inventory | Phone |
| --- | --- | --- |
| ![Dashboard](docs/screenshot-dashboard.png) | ![Inventory](docs/screenshot-inventory.png) | ![Dashboard on a phone](docs/screenshot-mobile.png) |

## Compared with the Python miner

[TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner) is a desktop application: it opens a window, needs Python and a graphical session, and keeps one account per copy.

TDM Go is built for the machine that has no screen.

| | TwitchDropsMiner | TDM Go |
| --- | --- | --- |
| Interface | Desktop window | A web page, on a phone too |
| Needs a display | Yes | No. It serves a web page |
| Install | Python, dependencies, GUI toolchain | One binary, its `public/` folder, and a SQLite file |
| Several accounts | One per copy | All of them in one process |
| Reach it from elsewhere | Screen sharing | A reverse proxy, with tokens |
| Memory | A Python process and a GUI | About 40 MB, measured while mining |

The memory row matters when you pick a small server: the miner is one Go process, so it runs comfortably on 512 MB.

## Releases

A tag is a release. Pushing `v1.2.3` builds five binaries and attaches them to a GitHub Release: Linux amd64, Linux arm64, macOS Intel, macOS on Apple silicon, and Windows amd64.

Each archive holds the binary, the built interface in `public/`, `.env.example`, the README and the licence. Unpack it and start the binary. The first start creates what it needs.

## What it does

- Signs in with a token copied from a browser sign-in, so no password reaches the server.
- Ranks campaigns by end time or by lowest availability, and mines only the games in your priority list when you ask for that.
- Watches a live channel per campaign and claims drops as Twitch issues them.
- Runs several accounts at once, each with its own token, settings and engine.
- Shows progress, channels, claims and logs on a phone, in English or Simplified Chinese.

## Run it

Download the archive for your platform from the [latest release](https://github.com/jerryshell/tdmgo/releases/latest), unpack it, and start it:

```bash
./tdmgo serve                # http://localhost:8000
./tdmgo serve --port 9000    # another port
```

`uname -sm` prints the system and the architecture, which together name the archive:

| `uname -sm` | Archive |
| --- | --- |
| `Linux x86_64` | `tdmgo_vX.Y.Z_linux_amd64.tar.gz` |
| `Linux aarch64` | `tdmgo_vX.Y.Z_linux_arm64.tar.gz` |
| `Darwin x86_64` | `tdmgo_vX.Y.Z_darwin_amd64.tar.gz` |
| `Darwin arm64` | `tdmgo_vX.Y.Z_darwin_arm64.tar.gz` |
| Windows | `tdmgo_vX.Y.Z_windows_amd64.zip` |

The `aarch64` row covers a Raspberry Pi 4 or 5 that runs a 64-bit system. The name states the architecture the binary was built for, and one built for another architecture does not run. A 32-bit Linux, such as `armv7l` or `i686`, has no archive: a dependency does not build with 32-bit integers. Use a 64-bit system.

There is nothing to configure first. The first start creates `storage/database.sqlite`, writes the application key to `storage/app.key`, and applies the schema. A later release applies its own migrations on restart.

The miner listens on every interface, so a phone on the same network reaches it at `http://<the machine's address>:8000`. It answers whatever host you open, until you name one in `APP_URL`. Add an account on the Accounts page, and sign in with Twitch.

The miner lets in anyone who reaches it until you create a token, under Access. Do that before the address leaves your network.

Keep `public/` beside the binary: the interface is served from disk, not from the executable. `.env.example` lists every setting, and you need it only to change one.

An AI assistant can read the project from the binary itself:

```bash
./tdmgo llmstxt     # how to run it, update it, and call its API, for this install
```

To keep it running:

```bash
pm2 start ecosystem.config.cjs   # port 8000
pm2 save
pm2 startup
```

Start pm2 from the folder that holds the binary. `GET /up` answers health checks.

pm2 appends the app's output to a log file and never rotates it, so the file grows until the disk fills. Install the rotation module and compress what it archives:

```bash
pm2 install pm2-logrotate
pm2 set pm2-logrotate:compress true
```

The live file stays plain text, so `pm2 logs`, `tail -f` and the fail2ban filter below keep reading it unchanged. Archived files carry a `.gz` suffix, and `zcat` or `zgrep` reads them.

### Keep the whole log

Only warnings and errors reach the log file, and a heartbeat line stays in memory for the Logs page. Raise the level to keep more:

```bash
TDMGO_LOG_LEVEL=call pm2 restart tdmgo --update-env
```

`error`, `warn`, `info` and `call` are the four levels, read in any letter case, and `call` is the whole stream: every request, every beat, every decision. The file then grows far faster than before, so install `pm2-logrotate` above.

### Upgrade

The [release page](https://github.com/jerryshell/tdmgo/releases) lists every version, and [CHANGELOG.md](CHANGELOG.md) says what changed in each. An upgrade replaces the binary and the interface, and keeps the two files that hold your data.

1. Read the version you run now. The boot line names it:

   ```bash
   pm2 logs tdmgo --lines 50 --nostream | grep "TDM Go"
   ```

2. Download the new archive on the machine, into the folder pm2 runs from. The file name follows the table above, with the new version in it:

   ```bash
   cd ~/tdmgo
   curl -LO https://github.com/jerryshell/tdmgo/releases/download/vX.Y.Z/tdmgo_vX.Y.Z_linux_amd64.tar.gz
   tar -xzf tdmgo_vX.Y.Z_linux_amd64.tar.gz
   ```

   Replace `vX.Y.Z` with the tag and the architecture with the one from the table above.

3. Replace the binary and the interface. Leave `.env` and `storage/` alone:

   ```bash
   cp tdmgo_vX.Y.Z_linux_amd64/tdmgo .
   rm -rf public && cp -r tdmgo_vX.Y.Z_linux_amd64/public .
   ```

4. Restart. The new binary applies its own migrations on start:

   ```bash
   pm2 restart tdmgo
   ```

5. The boot line names the new version:

   ```bash
   pm2 logs tdmgo --lines 50 --nostream | grep "TDM Go"
   ```

`storage/` holds the database and the application key, and `.env` holds the settings you changed. The archive carries neither, so do not delete them. To go back, download the older tag and repeat these steps.

### Reach it from another machine

The default already answers on the network. Three things can still block it:

- The firewall on the machine. Open the port:

  ```bash
  sudo ufw allow 8000/tcp            # Debian, Ubuntu
  sudo firewall-cmd --add-port=8000/tcp --permanent && sudo firewall-cmd --reload   # Fedora, RHEL
  ```

- `SERVER_HOST`, if an older `.env` pins it to `127.0.0.1`. Set `0.0.0.0`, then restart: the process reads `.env` at start, with `pm2 restart tdmgo`.
- The address you open must be the name in `APP_URL`, when you define one. A wrong `APP_URL` answers `400 The host ... isn't trusted` on every page.

To put the miner behind a reverse proxy, follow [deploy/1panel.md](deploy/1panel.md). The short version: the public name goes in `APP_URL`, and the proxy must pass `X-Forwarded-Proto` and must not buffer the log stream.

## Develop it

Needs Go 1.27+ and Node.js 22.18+, 24.11+ or 26+, the versions Vite supports. No display server and no Docker image are needed.

```bash
git clone git@github.com:jerryshell/tdmgo.git
cd tdmgo
npm ci
npm run build          # or: npm run dev, which serves assets instead
go run . serve
```

A checkout starts the same way as a release: the database, the key and the schema appear on the first run. Run `go run . migrate` when you want to see the migrations report.

Before a commit, in this order:

| Command | What it checks |
| --- | --- |
| `npm run check` | Oxlint with the React and accessibility rules, Oxfmt, and the TypeScript check; `npm run check:fix` applies what it can |
| `npm test` | The interface's unit tests: the message catalog, the time and duration helpers |
| `npm run test:tear` | Model tests: seeded runs of real calls against the app's JSON API, two at a time, for the state and concurrency bugs a single call cannot show |
| `npm run quality` | Dead code, unused dependencies, import cycles and duplicated blocks, across the whole project |
| `npm run audit` | The same checks on the files this branch touches, against `HEAD` |
| `go vet ./...` | Go vet across every package |
| `gofmt -w .` | Go formatting |
| `go test -race ./...` | The whole suite |
| `npm run screenshots` | Rebuilds `docs/` for a change the screenshots show |

`make build`, `make migrate` and `make run` wrap the common steps. The rules the code follows, and why, are in [AGENTS.md](https://github.com/jerryshell/tdmgo/blob/main/AGENTS.md). It stays in the repository, so a release archive does not carry it.

## Access

The miner lets in anyone who can reach it until a token exists. That is fine on localhost and wrong on a domain, and it is the one setting worth changing before the address leaves your network. Open Settings, then Access, and create a token.

The first token is always an admin token, and it signs in the browser that created it. From then on, every request needs a token, from any address.

An open miner hands the admin role to whoever creates the first token, so create it yourself before the address is public. The log names the address that did, and revoking that token opens the miner again. Behind a proxy, add the proxy to `TRUSTED_PROXIES` so the log names your address, not the proxy's.

| Role | Can do |
| --- | --- |
| Admin | Everything: start, stop, sign in to Twitch, change every setting, issue tokens |
| Guest | Read every page. Change nothing |

A token starts with `tdmgo_admin_` or `tdmgo_guest_`, so the role shows at a glance. Only an admin can read the list of tokens. A double click selects the whole text. Paste it on the sign-in page, or send it as `Authorization: Bearer <token>` from a script.

Anyone without a valid token gets 401 on `/api/*` and a redirect to `/access`. A guest sending a change gets 403.

### Lost the token text

When no copy of a token's text is left, the way back in is on the machine itself:

```bash
./tdmgo access:reset
```

It deletes every token and prints how many. From that moment the miner is open to anyone who can reach it, and no restart is needed: the guard reads the token table on every request. Create a new token at once under Settings, then Access, and it becomes the admin token. The command is a door, not a lock, so keep it to people who may already run anything on the host.

### fail2ban

The miner writes one line per refusal to its log, and the log is what fail2ban reads:

```
access denied ip=203.0.113.7 reason=invalid path=/api/status
access blocked ip=203.0.113.7 failures=7
```

`deploy/fail2ban/` holds a filter and a jail that match those lines. Copy them, point `logpath` at the miner's log, and reload fail2ban. The miner answers 429 for ten minutes after six refusals from one address. A fail2ban ban can last longer.

Refusals reach the process log, and that is the file the jail reads: pm2 keeps it in `~/.pm2/logs/tdmgo-error.log`.

Behind a reverse proxy the miner reads the client address from `CF-Connecting-IP`, then `X-Forwarded-For`, then `X-Real-IP`. It trusts those headers only when the peer is local or on a private network. With Cloudflare in front, the first header names the client and `X-Real-IP` holds the edge. Keep the miner reachable only through the proxy, and make sure the proxy sets those headers.

## Settings

| Scope | Settings |
| --- | --- |
| Every account | language, proxy, stream quality, refresh interval |
| One account | ranking mode, priority list, excluded games, badge and emote campaigns, available-drops check |

## Data

The SQLite database at `storage/database.sqlite` holds one Twitch token per account. Its file mode is `0600`, and every start tightens it again.

A token grants full access to a Twitch account. Never share the database file. If a token leaks, sign the account out in the miner, which revokes it at Twitch. A token never reaches a log line, and `GET /api/diagnostics` reports whether an account is signed in, never the text.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `SERVER_HOST` | `0.0.0.0` | Address to listen on; `127.0.0.1` keeps it on this machine |
| `SERVER_PORT` | `8000` | HTTP port |
| `APP_URL` | unset | The address you open. Unset trusts any host; a named one gets `400` elsewhere |
| `DATABASE_URL` | `sqlite:storage/database.sqlite` | Database file |
| `TDMGO_PROXY` | empty | Proxy for Twitch traffic until Settings holds one |
| `TDMGO_LOG_LEVEL` | `warn` | Lowest level the process log keeps: `error`, `warn`, `info` or `call`, read in any letter case. An unknown value keeps warnings and errors and says so at boot |
| `TRUSTED_PROXIES` | loopback and private ranges | Peers whose `X-Forwarded-*` headers name the client |
| `APP_ENV`, `APP_DEBUG` | `local`, `true` | Use `production` and `false` on a server |

## API

Every endpoint returns JSON under `/api`. Reads and miner actions accept `?account=ID` and fall back to the default account. Accounts are their own resource at `/api/accounts`. Start at `/api/status`.

## Troubleshooting

- `400 The host ... isn't trusted`: set `APP_URL` to the address you open.
- Nothing answers from another machine: open the port in the firewall, and check that `SERVER_HOST` is not pinned to `127.0.0.1` in `.env`. The default answers every interface.
- `logged_out`: the token expired or was revoked. Sign in again.
- `idle` with "no live channel found": no channel streams that game now. The miner retries on the next refresh.
- `error`: Twitch is unreachable. The miner backs off and retries on its own.
- `Syntax error: ")" unexpected` from the binary: the archive is for another architecture. Compare `uname -m` with the table above. Stop the wrong process with `pm2 delete tdmgo` before starting the right one, or pm2 keeps the old path.
- Otherwise: attach `/api/diagnostics` and the Logs page to a bug report.

Miner rules, architecture and invariants live in [AGENTS.md](https://github.com/jerryshell/tdmgo/blob/main/AGENTS.md).

Released under the [MIT License](LICENSE) © 2026 Jerry.
