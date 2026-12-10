# Contributor and agent guide

tdmgo is a Twitch Drops miner written in Go. Users install and run it. This file holds what you need to change it. User instructions live in `README.md`.

## The iron law: one source of truth (SSOT)

This is the project law. Every other rule in this file follows from it, and no rule overrides it.

A fact is a value, a name, a rule, or a reason. One fact has one source. A second copy is a bug: a change reaches one copy and not the other. A comment that restates the code is a second copy. A paragraph that repeats `README.md` is a second copy. A constant repeated in three pages is a second copy.

Where a fact lives:

| Kind of fact | Source |
| --- | --- |
| Install, run, upgrade, pm2, sign-in, configuration, API list, troubleshooting | `README.md` |
| Layout, developer commands, miner behavior, invariants, conventions | this file |
| A local rule or a non-obvious reason | the nearest code comment |
| A value the program acts on | its one declaration, in code or in `config` |
| Screenshots | `docs/` |

The law, applied:

- Name the source before writing. If none fits, use the closest one. Never add a third.
- When a fact changes, change its source and delete every other copy in the same commit. A commit that leaves a stale copy is not finished.
- A file that needs a fact from another source links to it. It does not repeat it.
- In code, a value has one declaration. Pages and handlers import it. Two pages with their own copy of the same string is a bug.
- In the interface, one measurement lives in `resources/js/components/ui.tsx`. A page imports the token and never writes the number again.
- Generated text is a view of a source, not a copy of it. `./tdmgo llmstxt` prints the facts it reads at run time, and the prose of `README.md`, so it cannot drift from either.
- Review rejects a duplicate fact, a stale copy, and a comment that restates the code.
- Delete what is no longer true. An old rule kept "for history" is a trap. Git remembers it.
- Nothing about the machine this runs on enters the repository. The section below lists what that means.

## One look for one thing

Consistency is this file's first law applied to what a person sees. The same kind of thing looks the same wherever it appears: a list row, a card, an empty state, a badge, a section aside. A screen that invents its own version of one of them is a second copy of a decision, and the two copies drift apart one edit at a time. Consistency is not decoration; it is how a reader learns the interface once and then trusts it everywhere.

- One measurement, one declaration. It lives in `resources/js/components/ui.tsx`. A page imports the token and never writes the number again. The tokens are named for the thing they draw, not for the number: `cardBody`, `cardRow`, `cardHead`, `cardFoot`, `cardTitle`, `bodyText`, `rowName`, `rowMeta`, `asideText`, `wordmark`.
- One component per pattern. A surface is `Card`, a titled block is `Section`, an empty card is `Empty`, a list that folds is `ShowMore`, the separator between two facts that can wrap is `Dot`, a short label is `Badge`, a control is `ActionButton` or `iconButton`. Writing a local version of one of these is drift, not a variant.
- One type scale. A page names a role (`bodyText`, `rowName`, `rowMeta`, `cardTitle`) and not a size; the sizes themselves are declared once, beside those tokens.
- One face per kind of content. `--font-mono` is for a value read as data: a count, a duration, a log line, an identifier, a slug. Names, labels and prose stay in `--font-sans`. A number inside a sentence is prose and keeps the sans face; a number that stands as a value is data.
- Rows in two columns line up. A list row is `rowName` over `rowMeta`, with integer line heights, so a badge beside a name cannot make one column a pixel taller than the other.
- Colour comes from the roles in `resources/css/app.css` (`ink`, `ink-soft`, `ink-faint`, `accent`, `success`, `warn`, `danger` and their pairings), never from a palette value typed into a page.
- One role, one scheme pair. A colour role is one `light-dark(light, dark)` declaration in `resources/css/app.css`, so it cannot have a value in one scheme and a hole in the other. A page asks for the role and never names a scheme, and `data-color-scheme` on `<html>` is the only mechanism: the server writes it from the reader's cookie before the first byte, so the first frame is already the chosen scheme.
- Every word comes from `resources/js/lang/index.ts`, in both languages, in the same commit.

`resources/js/consistency.test.ts` fails when a page or a shell component writes a measurement a token already declares. A review rejects a page that draws its own row, card, empty state or size, and a screenshot is part of the same fact: `npm run screenshots` after a change a screenshot shows.

## Nothing about the person who runs it

This repository is public, and the machine it was built on is not. A fact about a deployment never enters it: not in a file, not in a test fixture, not in a screenshot, not in a commit message, not in a commit author line. Git keeps a message forever, and a force push is the only way back.

Never write:

- A domain, a subdomain, a public address or a certificate name. Use `tdm.example.com`.
- An IP address, a port forward, or a Cloudflare, proxy or tunnel identifier. Use `203.0.113.7`, the range reserved for documentation.
- A user name or a home directory. Use `/home/<user>`.
- A token, a key, a password, an account login or a user ID.
- A hostname, a panel URL, a backup path, or the name of a private repository.

The rule covers commit messages and commit authors as much as files. A commit that names the deployment is a bug of the same kind as a screenshot that shows an account, and it is fixed the same way: rewrite it before anyone reads it.

`README.md`, `deploy/` and the screenshots are read by strangers. Write them for a reader whose server is not this one.

## Screenshots

A screenshot sits in a public README, so it follows four rules. `npm run screenshots` enforces all four, and `scripts/screenshots.mjs` holds the numbers: the size budget, the colour count, the frame sizes and the list of pages.

- The interface is in English.
- The account is gone. The script reads the login and the user ID from `/api/status` and replaces them with `demo`, then refuses to write a frame in which either one survives. Real identifiers never enter the repository, not even in the capture script.
- The frame is one viewport, not the whole page, because the inventory runs to thousands of pixels.
- The file is compressed for a README, not archived at full quality.

The script writes into `docs/`, which is the only home for screenshots, and `README.md` embeds them from there. Run it after a change that a screenshot shows, so the picture and the interface stay the same fact.

## Layout

- `miner/`: the engine. It imports no part of the web framework, so its tests run with plain `go test`.
  - `client.go`: token validation, GraphQL transport, rate limits, retries.
  - `token.go`: reads a token out of what a sign-in leaves behind.
  - `gql_ops.go`: operations and persisted-query hashes, copied from upstream TwitchDropsMiner. Update a hash when Twitch rotates it.
  - `api.go`: typed Twitch calls. It covers the inventory, campaign details, the directory, the playback token, the watch heartbeat, the claim, and the current drop.
  - `inventory.go`: maps Twitch JSON onto the `model.go` types.
  - `engine.go`: the state machine. Refresh, rank, channel pick, heartbeat, progress, claim. Settings, priority modes, claim dedupe and `OnClaim` live here.
  - `login.go`: the browser sign-in link and the token revoke.
  - `log.go`: ring buffer and watchers for the log stream.
  - `websocket.go`: live connection pool for drop progress, claims, notifications, and channel state.
  - `testdata/`: captured GraphQL fixtures.
- Settings hold `Proxy`, which the client and the websocket dialer both use for every request. It applies on the next login or reload, which is what the Refresh button does.
- `internal/access/`: the guard. Token minting and digests, the cookie, the role split, and the refusal lines fail2ban reads.
- `internal/minerapp/service.go`: application layer. Manages one engine per account, builds each client from the account's stored token, starts and stops the engines, persists per-account settings and claims, and answers the handlers with snapshots.
- `internal/minerapp/accounts.go`: account CRUD with default-account resolution and promotion, and the dashboard overview.
- `internal/minerapp/tokens.go`: the `account_tokens` store: read, store, delete, and the facts the interface and diagnostics read.
- `internal/minerapp/runtime.go`: one account's engine, log buffer, and mining loop.
- `handlers/`: one package per page, plus `api/` for the JSON endpoints and `gate/` for the page a caller without a token lands on.
- `commands/llmstxt.go` prints the project for an AI assistant. Its run time facts come from the config, and its API list comes from `routes/api.go`, so it cannot drift from either.
- `routes/web.go` renders Inertia pages, and every one of them is named. `bootstrap/app.go` sends each name's path to the interface as the shared `links` prop, so a page path lives in the route file alone. `routes/api.go` serves `/api/*`, under the per-client rate limit declared in `bootstrap/app.go`; the log stream asks to be left out of it.
- `resources/js/pages/`: Dashboard, Inventory, Games, Logs, Settings.
- `resources/js/lib/api.ts`: typed client for `/api/*`. Components use ui-sdk and Tailwind.
- `resources/js/lib/links.ts`: the pages the chrome offers, by route name, read from the shared `links` prop. The header and the command palette both read it.
- `resources/js/lang/index.ts`: the message catalog. `en` holds the keys and every other language is typed as `Record<MessageKey, string>`, so a missing or stale key fails the build. Add a language to `languages`, `languageNames` and the backend `miner.Settings` allowed set.
- `resources/js/i18n.tsx`: the provider and the `useT()` hook.
- `database/migrations/`: sessions, cache, jobs, and the two miner tables, `settings` and `claims`.
- `tests/feature/`: HTTP tests through `tests.New(t)`. Without `DATABASE_URL` the suite uses the app's SQLite database.

## Commands

The install, run and pm2 steps and the commands to run before a commit live in `README.md` under "Develop it", so this file states neither. What this file adds: a release has no deploy step of its own, because the binary applies its migrations when it starts.

Three checks answer to this file's law, and a commit runs them.

- `npm run check` is Oxlint, Oxfmt and the TypeScript check in one pass. The linter runs with the React hooks, React, accessibility and import plugins turned on, and with type information, so a hook dependency or a missing label is a build failure rather than a review comment. `vite.config.ts` holds its settings, not a second config file.
- `npm test` is Vitest through `vp test`, over the pure helpers the interface leans on: the message catalog and the time, duration and relative-time formatters. A component that only draws is not what it covers; a wrong minute or a missing translation is. It also holds the interface to "One look for one thing": `consistency.test.ts` reads the pages and fails one that writes a measurement a token already declares.
- `npm run quality` is fallow, and it is the check this file cannot state for itself: dead exports, unused dependencies, import cycles and duplicated blocks. A finding is a second copy of a fact or code nothing reaches, which is this file's first law. `npm run audit` runs the same checks on the files a branch touches, so an agent can run it before a commit.
- `.fallowrc.json` names the entry points the bundler does not declare (the Vite entry, the Inertia pages loaded by name, the scripts) and nothing else. Every rule stays at its default: a config that lowers a rule turns a finding into silence.

## What you start, you stop

A process this machine did not have before you started it is yours to end, in the same turn that ends your work. This covers a dev server, a built binary under a spare port, a probe of the deployed site, a watch loop, and every child of one.

- **A second copy of the miner runs on another database.** `./tdmgo serve --port 9000` in the checkout reads `storage/database.sqlite` and serves `public/`, the same two files the process people are using has open. Starting it is a write against a live install, and every click in its browser does too. Give it a `DATABASE_URL` and a `storage/` directory of its own, in a temporary directory outside the checkout, and start it there.
- **Stop it before you reply, not after.** `pkill` by the port you chose, then confirm with `ps` that nothing is left, and delete anything the run created outside the repository. A process left running is a surprise for the next person and a leak for the next agent.
- **The deployed process is not yours.** Restart it when the person asks, or when a change cannot take effect otherwise and you say what the restart interrupts. Killing it because a check was convenient is not allowed.

A rebuild while a process is running is the same hazard from the other side: `npm run build` replaces the files in `public/build/` and the running binary still holds the old manifest, so every asset answers 404 until a restart. Rebuild and restart together, or not at all. `TestTheBuildOnDiskIsTheBuildThePageAsksFor` fails when the two drift apart.

## Finishing work

A turn ends when the work is done, not when the next step is named. An agent that writes "now I will run the tests" and then ends its turn has stopped in the middle of the task, and the person has to ask it to continue.

- Do the next step before replying. A step that costs one call now costs one call plus a person's attention later.
- Report progress without ending the turn. A message about where the work stands is not a reason to stop working.
- Before a reply, read the list that drove the work. An item that is still open is a reason to continue, not to summarize.
- Say what is left undone, and why. A task left open with a stated reason is honest. A task left open between two replies is a surprise. A process that is still running is one of those open items, and "What you start, you stop" says how a turn leaves it.
- A check is not a result. Run it, read the output, and act on what it says before reporting.

## How the miner works

1. A sign-in takes the token itself, or the address Twitch's login page redirects to after a browser sign-in, which carries the token in its fragment. The miner asks `id.twitch.tv/oauth2/validate` which account the token belongs to and stores it. A 401 logs the miner out and waits for a new token. Twitch's device-code grant is not an option: it is issued only to the mobile web client, and GraphQL refuses the token it issues. Twitch only returns a token to a client's registered redirect address, so the address is copied back rather than sent to the miner. Another tool's cookie jar is not accepted, in any version: the stored credential is the token. Signing out revokes the token at Twitch and deletes the row.
2. Inventory comes from three GraphQL calls: campaigns in progress, the drops dashboard, and one detail query for each active or upcoming campaign. The first inventory of an account waits for that account's share of the interval before the engine asks Twitch anything: `accountID × 7s` taken inside the interval, so the accounts of one install do not start their refresh in the same second. The offset is the only thing it changes; every account still refreshes at the interval it is set to, and an offset of zero refreshes at once. A detail query that Twitch refuses is skipped. The detail queries travel twenty per request, `scanWorkers` of those requests at a time, and the answers are joined in the order the batches were cut, never in the order they arrive, so one inventory names its campaigns in the same order in every run. A campaign Twitch still lists as in progress is kept even when its status says expired, so its unclaimed drops can be claimed. A "service error" or "PersistedQueryNotFound" is retried once. "Service timeout", "request cancelled", "service unavailable" and "context deadline exceeded" are retried on the request loop's later attempts. A "server error" keeps the response with the error path set to nil, so one broken field does not fail the whole call.
3. Each refresh ranks the campaigns that can still be earned: the priority list in the user's order, then the selected mode. The list accepts any game name, even one without a campaign right now. A campaign that cannot pay out for this account is never mined: an unlinked one, or a badge and emote campaign while `EnableBadgesEmotes` is off. A refresh keeps the campaign already being mined while it can still earn, unless a game higher in the priority list has one, or the selected mode names a better one: an earlier deadline, or under `low_availability` a campaign at least a fifth tighter. A campaign takes over only when a tracked live channel of the same refresh can play it now, so a tighter deadline on a game nobody streams does not abandon the minutes already watched; the tracked set is rebuilt before the ranking is applied, and with no such channel the directory walk is the only thing that moves the miner. Exact ties rank by campaign ID, so the same ranking does not follow map order between refreshes. A manual pick holds until it can no longer earn. The engine walks the list until a campaign has a live channel. A special game is earned in a channel that plays any game.
4. Mining is a playlist heartbeat. Every 20 seconds the engine asks for a playback token, fetches a variant playlist, and sends a HEAD request for each segment, which is what Twitch counts as watching. The same beat reads the current drop back from GraphQL. A claim sends the payload again after `claimBeatDelay`, four seconds, on a goroutine of its own and only while the same channel is still watched, because Twitch needs 4 to 20 seconds to move a channel to its next drop and only a new payload starts it. A beat goroutine sends the payload alone whenever the last one is older than `heartbeatGap`, so a refresh, about a minute of GraphQL calls, does not pause the watch; every decision stays in the mining loop. A channel that stops reporting a drop is left after a streak of silent beats, and that streak survives a refresh that picks the same channel again, because a refresh runs between the beats and would otherwise keep the first silent beat forever.
5. A drop is claimed only when Twitch issues a `dropInstanceID`, and each drop ID is claimed once. Drops Twitch grants by itself appear as a claim-state flip and are recorded once, on the flip. A drop that runs `MaxExtraMinutes` past its requirement without confirmation is given up on until the next refresh, so the miner does not wait for minutes that never arrive.
6. Claim events reach storage through `EngineOptions.OnClaim`, never through log text.
6a. While signed in, a pool of websockets to `wss://pubsub-edge.twitch.tv/v1` subscribes to `user-drop-events`, `onsite-notifications`, and one pair of topics per tracked channel: `video-playback-by-id` and `broadcast-settings-update`. Twitch allows 50 topics per connection, so the pool opens one connection per 50 topics, up to eight. The account topics always live on the first connection. Progress minutes arrive in real time, a `drop-claim` event claims the drop at once instead of waiting for a refresh, and a drop reward reminder forces a refresh and deletes the notification. Liveness comes from a ping every 3 minutes with a 10 second pong timeout, never from a read deadline, because Twitch is silent while a drop is not progressing.
6b. Each refresh rebuilds the tracked channel set: the channels a ranked campaign names, or the busiest channels of its game, capped at `maxTrackedChannels`. The cap is the topic budget of the eight-connection pool, the same 199 channels upstream reaches. The engine picks the best tracked channel for the campaign being mined, so leaving one costs no request. The pick tries a game higher in the priority list first, then the campaign being mined, then the rest of the ranking. The viewer count and the allow-list flag order channels inside a campaign; neither moves the miner to another campaign. The dashboard lists the set. A manual switch is accepted only for a live channel that can earn a ranked campaign. A channel that goes offline, or that switches to another game, is left at once. Only a channel that is not being watched can trigger a switch, because a viewer change on the watched channel is not news and would loop. A stream-up event waits `onlineDelay`, two minutes, and a real stream check before the channel counts as online, because Twitch sends the event before the stream is live; once confirmed, it switches only for a game higher in the priority list. A stream-down cancels the pending check and takes the channel offline at once. When `AvailableDropsCheck` is on, a channel only survives the scan after Twitch lists the campaign among the ones the channel can pay out. One game's directory, and one channel's available drops, answer every campaign of that game in a scan, because those calls are the expensive part of a refresh: the channels are the same for all of them, and what a channel pays out is a fact about the channel, not the campaign. The available drops check of a whole scan travels in requests of twenty channels, because one request per channel was most of a refresh's time; the answer is keyed by the channel ID Twitch echoes back, since a batch carries no order, and the allow-list liveness of a campaign travels in one request the same way. The requests of a scan travel at once, `scanWorkers` of them in flight, so one round trip no longer waits for the one before it; only the requests are concurrent, and every answer is assembled and filtered on the scan's own goroutine, so one inventory builds one tracked set in every run. The client's limiter still paces the requests, so rule 7's rate holds however many are in flight. A channel Twitch refuses inside a batch is left out of the answer and named in one warning: the check treats it as a channel that pays out nothing, and the rest of the scan stands. The scan collects at most `maxScanCandidates` channels before it stops, four times the pool it fills, because the check removes candidates after they are collected and a budget of exactly the pool would starve the set. A scan walks only the campaigns that can pass a minute inside `scanWindow`, the hour ahead, because a campaign whose drops are all later costs a directory walk and can earn nothing; the ranking is not narrowed by that window, so the dashboard and the campaign pick still see every earnable campaign. A channel left for silence stays out of both picks for `silentLeaveCooldown`, and comes back only when no other channel can earn, because a channel that may still count beats no channel at all.
7. Two rate limits keep Twitch happy: 5 requests per second for GraphQL and 20 per second for playlist traffic.
8. Failed steps back off from 15 seconds up to 5 minutes. The wait ends early when the miner stops.
9. One Service runs one engine per account. Claims and the Twitch token belong to the account. Ending a session means revoking at Twitch: a sign-out and a delete both call `revokeToken` before the row goes, because a token that outlives its row still works. The token lives in the `account_tokens` table, never in a file and never on `models.Account` JSON. Settings split by what they describe. The proxy, the stream quality, the refresh interval and the interface language describe this machine and its network, so they are shared: they live in the settings bucket of account ID 0, which no account row occupies, and a save deletes the copy an older version left in the account bucket. Ranking, the priority list, the excluded games, badge campaigns, the available-drops check and the device ID describe one Twitch account, so each account keeps its own. The device ID is minted the first time an account asks for one and kept in that account's bucket, because one ID behind every account makes Twitch treat them as one device. A shared save reaches every running engine. The `is_default` flag names the account the interface opens. Every account, the default one included, can be deleted, and deleting the default promotes the oldest remaining account in the same transaction. Zero accounts is a valid state: `DefaultAccountID` returns a not-found error, JSON endpoints answer 404, and pages bounce to the Accounts page. `Start` starts every account, and one account stops alone.  N engines are N times the Twitch traffic from one IP: each engine keeps its own rate limiters, and there is no global limiter. The token lives only in the `account_tokens` table: a sign-in is a pasted token or address, and no code reads a credential file from disk. A `DefaultAccountID` error other than not-found means the database is not ready, as on a fresh install before `migrate`.

10. Access control. `internal/access` guards every route in the global stack. With no token stored the miner is open, which is the local default. The first token closes it: that token is forced to admin and its response carries the session cookie, so the person who turns access on is not the first one locked out. Anyone may create it, because the miner ships open and a first-run prompt is a wall, not a lock: the log names the address that did, and revoking the token opens the miner again. A token's text is a credential, so the token list is admin-only, and a guest reads neither the proxy password nor a device code. A write from another origin is refused by `internal/csrf` on top of the cookie's `SameSite=Lax`. Every refusal and failed request reaches the log as one line: `internal/logsafe` flattens a request value, so a caller cannot forge a fail2ban line. A token's text is `tdmgo_admin_` or `tdmgo_guest_` plus 160 random bits, kept sealed with the application key so an admin can read it again, and checked against its SHA-256 digest. When no copy of the text is left, `./tdmgo access:reset` deletes every row with the same statement the startup purge uses, and the miner is open again without a restart: the guard reads the table on every request. The browser keeps that digest in an HttpOnly cookie named after it, and scripts send the text as `Authorization: Bearer`. That cookie is exempt from `EncryptCookies`, because the guard reads it before the web stack runs and an encrypted value cannot be compared. A guest may read and nothing else: a write from a guest is 403. Every refusal writes one line, shaped `access denied ip=<host> reason=<why> path=<path>`, because fail2ban reads those lines. Six refusals from one address add a ten-minute 429. The system log repeats warnings and errors on stderr, so the lines reach the pm2 log file the filter reads. `TDMGO_LOG_LEVEL` raises that level for the system stream and every account's, and an account's line starts with `account=<id>`, so one file holds several accounts. The system stream keeps its prefix-free shape, because the fail2ban filter matches it. Behind a proxy the client address comes from `CF-Connecting-IP`, then `X-Forwarded-For`, then `X-Real-IP`, and only when the peer is local or private.

## Pushing

A push reports itself and ends the work. After `git push`, name what landed (`git log --oneline origin/main..HEAD` printed the commits that went up) and stop there. The CI run is not part of the turn: waiting for it costs the person minutes they did not ask for, and a red build reaches the agent as a message, so it is found without watching. The linear-history check in Conventions is a pre-push check, not a reason to watch.

A release is the one exception. The Release workflow builds the archives a stranger downloads, so it is watched: `## Releasing` step 4 says why.

## Releasing

The project owner says "release". That means four steps, in this order:

1. Pick the version: the next tag above the last one, `vMAJOR.MINOR.PATCH`.
2. Rename the `## Unreleased` section of `CHANGELOG.md` to that version. The workflow prints the section for the tag as the release notes, and fails the build when it is missing.
3. `git tag -a vX.Y.Z -m "vX.Y.Z"` and `git push origin vX.Y.Z`.
4. Watch the Release workflow. It builds and attaches every archive.

A version number in `CHANGELOG.md` belongs to a tag that exists. A commit that does work, without a release, appends to `## Unreleased` and names no version: `TestTheChangelogNamesOnlyReleasedVersions` fails a section whose tag is missing.

`.github/workflows/release.yml` holds the matrix and the archive layout, so this file does not repeat them. A release build stamps the tag into the binary: `GET /api/diagnostics` reports it, and a binary built from a checkout reports `(devel)`.

The migration history is one file, `2026_12_07_000000_init`. A schema change is a new migration beside it, never an edit to it: installs already recorded it.

## Guards

Each rule in "How the miner works" has a test. This list maps a rule to the test that fails when it breaks, without restating the rule. The name of the test is the fact: `TestEveryGuardNamesATestThatExists` reads this list and fails when a name no longer exists, so a renamed test is renamed here in the same commit.

- Rule 1, a rejected token logs out: `TestARejectedTokenLogsTheEngineOut`, `TestARejectedTokenStopsInsteadOfRetrying`.
- Rule 2, the accounts of one install do not start their refresh in the same second: `TestEachAccountStartsAtItsOwnOffset`, `TestTheFirstRefreshWaitsForTheStagger`.
- Rule 2, one refused detail does not stop a refresh: `TestFetchInventoryReadsThreeCallsIntoOneInventory`.
- Rule 2, the detail queries of one inventory travel twenty per request and several at a time, joined in batch order: `TestTheInventoryAsksForDetailsSeveralAtATime`.
- Rule 2, transient GQL errors retry and a server error keeps partial data: `TestAServiceErrorIsRetriedOnce`, `TestASecondServiceErrorIsNotRetriedAgain`, `TestATransientGQLErrorIsRetriedOnTheNextAttempt`, `TestAServerErrorKeepsThePartialData`.
- Rule 3, a campaign without a stream does not idle the miner: `TestPickAnyChannelFallsBackWhenTheTopCampaignHasNoStream`.
- Rule 3, a campaign that cannot pay out is never mined: `TestAnUnlinkedCampaignIsNeverMined`, `TestBadgeCampaignsNeedTheSettingOn`.
- Rule 3, a special game is earned in any channel: `TestASpecialGameIsEarnedInAnyChannel`.
- Rule 3, the priority list keeps the user's order: `TestChooseCampaignKeepsThePriorityListOrder`.
- Rule 3, a refresh holds the campaign it is mining: `TestLowAvailabilityHoldsTheCurrentCampaign`, `TestACampaignSwitchesOnlyWhenClearlyTighter`, `TestThePriorityListStillPreemptsTheHeldCampaign`, `TestAnEarlierDeadlineStillTakesOver`, `TestAManualPickHoldsAgainstTheRanking`.
- Rule 3, a takeover needs a channel that can play it now: `TestACampaignWithoutAChannelDoesNotTakeOver`, `TestARefreshKeepsTheChannelThatStillEarns`.
- Rule 3, exact ranking ties stay in one order: `TestTheRankingIsDeterministicWhenCampaignsTie`.
- Rule 6b, a manual switch needs a live channel that earns a campaign: `TestWatchChannelSwitchesToATrackedChannel`, `TestWatchChannelRejectsAChannelThatCannotBeWatched`.
- Rule 6b, a channel pick follows the campaign being mined: `TestTheChannelPickFollowsTheCurrentCampaign`.
- Rule 6b, a stream-up in an unprioritized game does not switch: `TestAStreamUpFromAnUnprioritizedGameDoesNotSwitch`.
- Rule 6a, the connection pool grows with the topic count and subscribes each topic once: `TestTheWebsocketSpreadsTopicsOverConnections`, `TestSetTopicsSubscribesAndUnsubscribes`.
- Rule 6b, the tracked channel cap fills the pool exactly: `TestAFullChannelSetFitsTheTopicBudget`, `TestShardCountMatchesTheTopicBudget`.
- Rule 6b, a stream-up event waits for the real stream check: `TestAStreamUpEventConfirmsTheStreamBeforeItCounts`.
- Rule 6b, the available drops check filters the scan: `TestTheAvailableDropsCheckFiltersChannels`.
- Rule 6b, one game directory answers all of its campaigns in a scan: `TestAScanAsksEachGameDirectoryOnce`.
- Rule 6b, one channel's available drops answer all of its campaigns in a scan: `TestTheAvailableDropsCheckAsksEachChannelOnce`.
- Rule 6b, a scan walks only the campaigns that can progress within the hour, and the ranking is not narrowed: `TestTheScanSkipsWhatCannotStartWithinTheHour`, `TestTheScanScopeLeavesTheRankingAlone`.
- Rule 6b, the checks of a scan travel twenty channels per request: `TestAScanAsksTwitchOnceForTwentyChannels`.
- Rule 6b, the requests of a scan travel at once: `TestAScanAsksTwitchConcurrently`.
- Rule 6b and rule 7, asking at once does not mean asking faster, because every request waits for the limiter: `TestTheScanKeepsTwitchUnderTheRateLimit`.
- Rule 6b, one refused channel does not empty the scan, and the log names it: `TestAChannelThatFailsTheCheckDoesNotEmptyTheScan`.
- Rule 4, a claim sends the watch payload again, and a stopped engine sends none: `TestAClaimSendsTheWatchPayloadAgain`, `TestAClaimOnAStoppedEngineSendsNoBeat`.
- Rule 5, an overrunning drop is dropped until the next refresh: `TestADropThatOverrunsItsMinutesIsGivenUpUntilRefresh`.
- Rule 4, a refresh does not pause the watch: `TestTheWatchContinuesWhileTheMinerIsBusy`.
- Rule 4, the beat fills a stall and never doubles a normal beat: `TestTheBeatOnlyFillsAGap`, `TestAStoppedMinerSendsNoHeartbeat`.
- Rule 4, a channel that stops reporting drops is left: `TestProgressMissesClearTheWatchAfterTenSilentBeats`.
- Rule 4, a refresh that picks the same channel does not restart its silent streak: `TestARefreshDoesNotForgetASilentChannel`.
- Rule 4, a manual switch and the mining loop write the silent streak under one lock: `TestAManualSwitchAndTheMiningLoopDoNotRaceTheStreak`.
- Rule 6b, a channel left for silence is skipped while another channel can earn: `TestTheTrackedPickLeavesOutASilentChannel`, `TestTheDirectoryScanLeavesOutASilentChannel`.
- Rule 5, a claim needs an issued ID and happens once: `TestClaimFinishedIgnoresDropsWithoutClaimID`, `TestClaimFinishedClaimsEachDropOnce`.
- Rule 5, a grant is counted once: `TestGrantedDropsAreCountedOnceAfterTheBaseline`, `TestGrantedDropsDoNotRepeatADropTheEngineClaimed`.
- Rule 5, a claim that finishes a campaign keeps mining: `TestAClaimOnTheLastDropKeepsMining`, `TestAClaimOnACampaignWithDropsLeftKeepsIt`.
- Rule 5, a claim that landed while an inventory was in flight is not ranked again: `TestAClaimDuringARefreshIsNotRankedAgain`, `TestARefreshWithoutAClaimRanksTheInventoryAsItIs`.
- Rule 5, a drop with no minutes to watch and an id is done everywhere, not only in the count: `TestAZeroMinuteDropIsDoneEverywhere`.
- Rule 5, a campaign with nothing left to earn names the drop it finished on: `TestNextDropNamesWhatACampaignStandsOn`.
- Rule 7, the two request rates and the client's ceilings: `TestTheClientKeepsTwitchUnderItsTwoRates`, `TestLimiterSpacesOneCallPerInterval`.
- Rule 8, backoff growth and early exit on stop: `TestFailureBackoffGrowsAndStopsAtFiveMinutes`, `TestABackoffWaitEndsWhenTheMinerStops`.
- Rule 9, `Start` covers every account and one account stops alone: `TestStartCoversEveryAccount`.
- Rule 9, settings and claims stay per account: `TestSettingsAndClaimsStayPerAccount`.
- Rule 9, the language is stored once for all accounts: `TestTheLanguageStaysGlobal`.
- Rule 9, a shared setting reaches every account and a per-account setting does not: `TestSharedSettingsReachEveryAccount`, `TestASharedSaveLeavesNoAccountCopy`.
- Rule 9, the default account can be renamed, and deleting it promotes the oldest remaining account: `TestAccountsCanBeCreatedRenamedAndDeleted`, `TestDeletingTheDefaultAccountPromotesTheOldestRemaining`.
- Rule 9, zero accounts is a valid state, and the first new account becomes the default: `TestEveryAccountCanBeDeleted`, `TestStartOverZeroAccountsIsQuiet`.
- Rule 9, a token is stored once per account, never serialized, and logout clears the row: `TestTokensLiveInTheDatabaseAndNeverOnTheAccountJSON`, `TestLogoutClearsTheStoredToken`.
- Rule 9, every account has its own device ID, and the install-wide row an older version kept is dropped: `TestEachAccountGetsItsOwnDeviceID`, `TestTheDeviceIDMigrationDropsTheSharedRow`.
- Rule 9, deleting an account revokes its token at Twitch first, and still deletes it when the revoke fails: `TestDeletingAnAccountRevokesItsToken`, `TestADeleteStillRemovesTheAccountWhenTwitchRefusesTheRevoke`.
- Rule 9, the database file that stores tokens is tightened to mode `0600`: `TestChmodDatabaseFileTightensTheDatabaseAndItsSiblings`.
- Rule 9, a claim write is stamped with its account: `TestStoreClaimRecordsTheEngineEvent`.
- Snapshots copy their data, so readers never race the writer: `TestSnapshotCopiesDropsSoProgressWritesDoNotRace`, `TestSnapshotDoesNotShareTheSettingsSlices`.
- A claim write uses the application context, and a panicking handler is recovered: `TestStoreClaimWithoutARunningMinerIsSkipped`, `TestAPanickingClaimHandlerDoesNotStopTheEngine`.
- A slow log watcher cannot block the engine: `TestLogBufferAddNeverBlocksOnASlowWatcher`.
- A pasted token is validated before it replaces the working one: `TestABadPasteLeavesTheStoredTokenIntact`, `TestValidateRejectsForeignClientID`.
- A pasted token signs the miner in and a sign-out revokes and clears the row: `TestASignInStoresTheTokenNotTheAddress`, `TestLogoutClearsTheStoredToken`, `TestRevokeTokenAsksTwitchToInvalidateIt`.
- No HTTP failure stays silent: `TestFailedRequestsLandInTheSystemLog`.
- A refused paste logs without the body: `TestABadPasteWarnsInTheAccountLogWithoutTheToken`.
- The logs page streams the account it rendered, never the system stream: `TestTheLogsPageNamesTheAccountItRendered`.
- A channel switch names the channel it leaves and the campaign that moved it: `TestAChannelSwitchNamesTheChannelItLeaves`.
- The html element names the language the page is in, so a screen reader picks the right voice: `TestTheDocumentNamesTheLanguageItRendered`.
- The html element names the scheme the reader picked, so the first frame is already dark: `TestTheDocumentNamesTheSchemeTheReaderPicked`.
- Every file `README.md` links to ships in a release archive: `TestTheReleaseHoldsEveryFileTheReadmeLinks`, with the list in `deploy/archive.txt`.
- A build writes the manifest the page asks for, so a rebuild is never left waiting for a restart: `TestTheBuildOnDiskIsTheBuildThePageAsksFor`.
- `./tdmgo llmstxt` prints this install's facts, the README's words, and the live routes: `TestTheLLMsTxtCommandTeachesTheProject`.
- A version section in `CHANGELOG.md` names a tag that exists: `TestTheChangelogNamesOnlyReleasedVersions`.

- Account CRUD and the default promotion log into the system stream: `TestAccountLifecycleLogsTheSystemStream`.
- Rule 10, the miner is open until a token exists: `TestAccessIsOpenUntilATokenExists`.
- Rule 10, the first token is admin and signs its creator in: `TestTheFirstTokenIsAdminAndSignsIn`.
- Rule 10, a guest reads and cannot write: `TestAGuestReadsAndCannotWrite`.
- Rule 10, a refusal answers 401 and logs a line fail2ban can read: `TestARejectedTokenIsRefusedAndLogged`.
- Rule 10, a token can be renamed without disturbing its text: `TestATokenCanBeRenamed`.
- Rule 10, deleting every token opens the miner again without a restart, and the reset command says how many it deleted: `TestTheResetCommandOpensTheMinerAgain`.
- The process log keeps warnings and errors until the level asks for more, and a value it cannot read falls back to them and says so once: `TestTheLogSinkKeepsItsLevelThreshold`, `TestAnUnreadableLogLevelSaysSoOnce`.
- Logging, an account's line in the process log names its account: `TestTheAccountLogSinkNamesTheAccount`.
- A page path lives in the route file: every page shares the address of every other one: `TestEveryPageKnowsWhereTheOthersAre`.
- The tab names the application before a page's own title replaces it: `TestTheDocumentNamesTheApplication`.
- The footer names the build that served the page, because the version is stamped into the binary and the interface keeps no copy: `TestEveryPageNamesTheBuildItCameFrom`.
- One client's API calls are bounded, so a loop in one tab cannot spend the process's time on itself: `TestAFloodOfAPICallsIsThrottled`.
- A stop signal ends every mining loop, and the log says why: `TestStopOnSignalEndsEveryMiningLoop`.
- A claim is "today" by the application clock, so a test can move a day: `TestClaimedTodayFollowsTheApplicationClock`.
- An unknown path answers 404 for every method, and under the API prefix it answers JSON: `TestAnUnknownPathAnswersNotFoundForEveryMethod`.
- Rule 10, a link hands its token to the sign-in page, and the address keeps it so a reload does not lose it: `TestASharedLinkFillsTheField`.
- Rule 10, a refused sign-in is counted and blocked like any other refusal: `TestARefusedSignInIsCounted`.
- Rule 10, a guest reads no token text, no proxy password and no device code, and the log names the address that created the first token: `TestAGuestReadsNoCredentials`, `TestTheFirstTokenSaysWhereItCameFrom`.
- Rule 10, a cross-site write is refused, a bearer token is not, and a forwarded header from an untrusted peer is ignored: `TestAnotherOriginCannotWrite`, `TestATrustedProxyNamesTheClient`.
- One line per event, even when a request carries a newline: `TestARefusalForgesNoLogLine`.
- Rule 10, a value from the request stays on one line, inside the cap, and is never cut inside a character: `TestLineKeepsOneLine`, `TestLineStaysInsideTheCap`, `TestLineNeverSplitsACharacter`.
- Rule 6b, the tracked channel set never grows past the topic pool: `TestTheTrackedSetNeverGrowsPastThePoolCap`.

## Secrets

A Twitch token is a credential, and so is the SQLite database that holds it. Never print a token, never paste one into an issue, and never add one to a test fixture. The file mode, the diagnostics endpoint, and the ignore list are facts of `README.md`.

## Logging

Every critical path logs one line, so a bug report can be reconstructed from the log stream alone. This is a project rule, not a preference.

- Levels: `INFO` for state transitions and lifecycle events, `CALL` for per-beat details, `WARNING` for refused or degraded operations, `ERROR` for failures that need attention.
- Account events log into the account's own stream. Cross-account events log into the system stream, account `0`, read with `GET /api/logs?account=0`. Those events are account CRUD, failed HTTP requests, and boot facts.
- The process log keeps `WARNING` and `ERROR` until `TDMGO_LOG_LEVEL` asks for more, and every account's stream writes there too, each line starting `account=<id>`. The system stream writes no prefix, because the fail2ban filter matches its shape. A value the level cannot read falls back to `WARNING` and says so once, at boot.
- One line per event: what happened, to what, and the numbers. Those numbers are minutes and status. A refused paste explains itself without echoing the body. A token never reaches a log line.
- A critical path that fails silently is a bug: validation refusals, token stores and deletes, sign-in outcomes, default promotion, backoff, reconnects, and failed HTTP requests all log.

The HTTP failure middleware lives in `internal/httplog`. The guard tests live in `tests/feature/logging_test.go`.

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks. Use the `writing-laravel-go-apps` skill to find the exact Markdown docs for the installed `go.laravel.com` version.
- Match the sibling files before adding code. Keep folders by domain. Keep a model's policy beside the model. Group small sets of events or listeners instead of giving each type its own file.
- Keep handlers lean and resource-oriented, using standard actions (`Index`, `Show`, `Store`, `Update`, `Destroy`). When an operation does not fit those verbs, make a focused sub-resource package.
- Write direct, idiomatic Go. Prefer clear domain names, short functions, and shallow structure over speculative abstraction. Comment the non-obvious reason, never the code itself.
- Test app behavior, not framework behavior. Use HTTP feature tests for endpoints, direct tests for jobs, listeners, and engine rules, and a Vitest file beside the helper a page reads a number or a word from.
- React Compiler runs in the build, so a component is memoized without `useMemo` or `memo`. Write the plain version; keep a hook dependency list honest for the linter, not for performance.
- Write documentation, code comments, and commit messages in English. Chinese copy uses Twitch's own words: 掉宝 for Drops, 挂机 for mining. Never 挖矿 or 矿机, which a vendor's filter reads as crypto mining.
- History on `main` is linear. A branch lands with `git rebase` or `git cherry-pick`, never `git merge`, and a pull request lands with squash or rebase in the repository settings. A merge commit carries no diff of its own: `git show` and `git show --stat` print nothing for it, so a reader cannot tell it from an empty commit, and what it carries already exists in the branch it merged. `git log --merges origin/main..HEAD` prints nothing before a push, and CI fails when it does not. A commit that looks empty is judged with `git diff --quiet <commit>^ <commit>`, never with `git show`.

## External references

The syntax and the behaviour of every dependency belong to its own documentation. Before changing a call, read the page that covers it. Each index below is one file an assistant can read whole, and the page each fact came from is named in the comment beside it.

The installed versions decide which docs apply. `go.mod` names the framework and `package.json` names the frontend libraries; read the docs for those versions, never for another language's port of them.

- Twitch: https://dev.twitch.tv/docs/llms.txt. The device-code flow, for example, is documented at https://dev.twitch.tv/docs/authentication/getting-tokens-oauth, and it explains why only a registered client can ask for a code.
- Laravel for Go: https://laravel.com/go/docs. The install, config, routing, validation, database, Inertia and testing guides. The same pages ship in the installed module, and `go list -m -f '{{.Dir}}/docs' go.laravel.com` prints where. That is the copy that matches this version, and the `writing-laravel-go-apps` skill reads it.
- React: https://react.dev/llms.txt. The hooks, the Rules of React, and the Compiler. Read the page for the hook in hand before reaching for a ref or an effect.
- ui-sdk: `node_modules/@ui-sdk/react/docs/llms.txt` in this checkout, which is the release `package.json` installs. It holds the parts, props, state and styling hooks of every component, and `core.md` next to it covers building one. The website is https://ui-sdk.dev/llms.txt, and https://ui-sdk.dev/docs/react/llms.txt is the React half. A primitive is styled in `resources/css/app.css` by its `data-slot` and its state attributes, never by a generated class.
- shadcn/ui: https://ui.shadcn.com/llms.txt. Not a dependency, and it is not installed: ui-sdk renders every primitive. Read it only for what a component means to be, its states and its accessibility rules, which ui-sdk follows too. Never copy its code, which is React components built on Radix.
- Vite: https://vite.dev/llms.txt. The build, the dev server and the plugin API. Every option this project sets lives in `vite.config.ts`, next to the plugin it belongs to.
- Vite+: https://viteplus.dev/llms.txt. The `vp` commands the scripts wrap: `vp check` lints and formats, `vp test` runs Vitest, `vp build` bundles.
- Oxc: https://oxc.rs/llms.txt. Every Oxlint rule with its category and whether it can fix itself, one page per rule at the path the index gives, and Oxfmt's options. The linter and the formatter this project runs are this toolchain's, so a rule's own page is where its meaning lives.
- Fallow: https://fallow.tools/llms.txt. Dead code, dependency hygiene, duplication, import cycles, and the changed-code audit. `fallow explain <issue-type>` prints what one finding means and how to fix it.

A page wins over a memory, and the installed module wins over the website when the two disagree.

## Skills

Load the skill under `.agents/skills/` that matches your task:

- `writing-laravel-go-apps`: version-matched framework docs, structure, handlers, Go style.
- `database-and-models`: models, queries, relationships, migrations, factories.
- `validation-and-input`: `r.Validate`, `r.Query`, `validation.For`, custom rules.
- `auth-and-authorization`: sessions, `models.CurrentUser`, `auth.Ability`.
- `queues-and-workflows`: jobs, workflows, events, listeners, scheduled tasks.
- `testing-laravel-go-apps`: feature tests, factories, fakes, scheduled code.
- `inertia-frontend`: Inertia pages, forms, shared props, Vite Plus assets.
- `upgrading-laravel-go`: upgrading `go.laravel.com` and applying upstream changes.
