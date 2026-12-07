# Changelog

What changed in each release, in the words a person reads before upgrading. The release workflow prints the section for a tag as that release's notes, so a tag without a section here fails its build.

## v0.5.2

- The allowed-channel line on an inventory card shows the channel names. Two of Twitch's answers name a channel differently, and the reader only knew one spelling, so the line read `Allowed channels: , , , ,`.
- A channel with no name at all is left out of that line instead of becoming an empty entry.
- A switch, a footer link and the sign-out link now take a finger tap, not a pinpoint. Their text is small, so the target is padded and the page does not move.
- A duration reads in the interface's own units: `2 小时 15 分钟` in Chinese, not `2h 15m` in the middle of a Chinese sentence.

## v0.5.1

- A field marks keyboard focus with its own border and a soft halo instead of the browser outline, which drew a purple frame outside the field and made a card look broken.
- The command palette marks focus on the row that holds its field, so the palette keeps one clean edge.

## v0.5.0

Breaking: a pasted cookie jar is no longer accepted. The sign-in takes a Twitch access token, or the address a browser sign-in lands on. It is the setup a browser gives you; another tool's jar file is not needed to mine.

- The stored credential is the token, in a table of its own (`account_tokens`) instead of a whole aiohttp jar. An upgrade copies the token out of each stored jar and drops the jar table, so no one has to sign in again.
- `POST /api/cookies` became `POST /api/sign-in`, with `{"token": "…"}`. The per-account route is `POST /api/accounts/{account}/sign-in`.
- `cookie_jar` in the status payload is now `signed_in`. Diagnostics reports `sign_in`, never the size of a jar.

## v0.4.7

- The sign-in stands open on the Settings page while an account is signed out: three numbered steps, the field, and the button. It was hidden behind a collapsed row, which is where a rare action belongs, not the only way in.
- Signed in, replacing the token stays behind one click.

## v0.4.6

- A pasted token is stored as a cookie jar, so the account stays signed in after a restart. The sign-in accepted the address Twitch redirected to but stored that text as it came, and the next start could not read a token out of it.

## v0.4.5

- The sign-in field shows the shape it wants, an address ending in `#access_token=…`, instead of a cookie jar. The file picker is gone with it: one field, one button.

## v0.4.4

- Signing in with Twitch works again. Twitch's device-code grant is issued only to its mobile web client, and GraphQL refuses the token that grant returns, so the flow could never sign an account in. The Setting page now opens Twitch's login page in a browser, and the sign-in takes the address it lands on, which carries a token GraphQL accepts.
- The sign-in field accepts a bare access token, that address, or a cookie jar.
- The database, the API and the page stop offering the device-code endpoints.

## v0.4.3

- The dashboard button now stops and starts mining, and a stopped account stays stopped after a restart. The stop is stored beside the account's settings; the start clears it.
- The state reads `stopped` instead of `paused`, in the API and on the page.

## v0.4.2

- A save from the address you actually opened is no longer refused. The check compared the browser's origin with `APP_URL`, so a phone on the LAN address saw "the request came from another site" while the setting was fine.
- The Access panel works again on an install with no token, which is open by design. It asked for the token list with a rule only an admin satisfies.
- A refused write answers JSON with a readable reason, not an HTML error page.

## v0.4.1

- The address the miner reports follows the port it listens on. With `SERVER_PORT` set and `APP_URL` unset, the banner said 8000 while it served another port.

## v0.4.0

- `./tdmgo llmstxt` prints the project for an AI assistant: the facts of this install, the README's own text, and the routes the server registers.
- The boot log names the version, so an upgrade can be checked without a token.
- README gained an Upgrade section for GitHub Releases: replace the binary and `public/`, keep `.env` and `storage/`, restart.
- `AGENTS.md` states one source of truth as the iron law, and a generated text as a view of its source.

## v0.3.0

- The miner listens on every interface out of the box, and answers whatever address you open until `APP_URL` names one. A phone on the same network needs no setup.
- The first token can come from any address. The log names the address that created it, and revoking that token opens the miner again.
- A guest can no longer read the token list, the proxy password, or a device code in progress.
- A newline in a requested path can no longer forge a fail2ban line.
- Cross-site writes are refused, and `TRUSTED_PROXIES` decides whose forwarded headers name the client.
- The access page is not cached, and the session cookie is `Secure` behind a TLS proxy that says so.

## v0.2.1

- The release archive carries what the README links to: the reverse proxy guide, the screenshots, and the pm2 process file.
- pm2 waits 25 seconds for in-flight work on stop, instead of killing the process after 1.6 seconds.
- The browser tab says TDM Go instead of Laravel on a fresh install.

## v0.2.0

- Runs with no configuration. The first start creates `storage/database.sqlite`, writes the application key to `storage/app.key`, and applies the schema. A later release applies its own migrations on the same start.
- The Logs page follows the account it renders. It used to fill from the system stream and then jump to the account's lines.
- The screens stopped flickering: a failed poll keeps the last good answer, an old answer cannot paint over a newer one, a label that swaps keeps one width, and the drop bar restarts at a new drop.
- Focus rings are visible again on fields, the command palette, and the number input. Animation obeys `prefers-reduced-motion`.

## v0.1.0

First release. Linux amd64 and arm64, macOS Intel and Apple silicon, Windows amd64.
