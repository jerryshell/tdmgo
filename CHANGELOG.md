# Changelog

What changed in each release, in the words a person reads before upgrading. The release workflow prints the section for a tag as that release's notes, so a tag without a section here fails its build.

## Unreleased

- The framework moves to v0.5.0. Refused sign-ins and refused tokens are counted per IPv6 `/64` network, so an address rotating inside its own network meets the same block, and the log line still names the exact address fail2ban bans. The framework also retries once on a dropped database connection, including writes; SQLite is the only driver here, and the tables whose writes must not repeat keep their unique indexes.
- The framework moves to v0.6.0. The trusted proxy list is set through the renamed `m.TrustedProxies` setting with the same value as before. No table name, route parameter, command or job changes, and nothing a person reads changes.
- The framework moves to v0.7.0. Nothing in the guide applied: the app has no decimal comparison, no job chain or workflow, no asset URL, no prompt default and no custom user provider. Nothing a person reads changes.

## v0.13.0

- A stopped account stays stopped after a sign-in or a sign-out: the state reads `stopped` until someone presses Start.
- Two calls at once leave one state: start and stop agree on running, a settings read beside a save sees one whole profile, and a sign-in, reload, logout or delete keeps the stored Twitch token and the engine client together.
- An account name or a settings list with a newline stays on one log line, so it cannot forge a second fail2ban line.
- Every game name opens Twitch. The dashboard campaign card, queue, recent claims, account overview, account list, excluded-game chips and priority names without a slug all link to the game's Twitch category, or to Twitch's search for its name when no slug has arrived yet. An excluded-game chip now separates the name link from the control that includes the game again, and the queue, claims and account summaries carry the game slug from the engine.
- A log line can be selected and copied with the mouse or a long press. Only a line whose message is cut off at an ellipsis takes a press to open; the press that ends a text selection is ignored, and a line that fits is plain text, so it no longer looks clickable and does nothing.
- The interface holds together at 320 pixels when the data is worst-case. The account overview grid no longer widens the dashboard to the width of a long account name, the campaign card and priority rows move their counts under the text when the line is too narrow, an alert dialog breaks a long account or token name inside its box, the account list truncates a name in its drawer, the excluded-game chips wrap, a game keeps its priority rank beside a truncated name, the sign-in header keeps its wordmark on one line, the log level column truncates an unknown level, and a claim date grows instead of wrapping.
- A huge count keeps its cell and its meaning. Counts use the language's grouping, compact above a million, with the exact number in the title; drop minutes and viewers follow the same rule, and one viewer or one tracked campaign reads in the singular. An account name that starts with an emoji wears the whole emoji in its avatar instead of half a character.
- The framework moves to v0.4.0. Every model embeds `model.Model`, so the framework tracks the connection that returned a row and the relationships it loaded. Nothing a person reads changes, and no migration runs.

## v0.12.0

- The priority queue shows the measures its order comes from. Each row names the game's place in the priority list (`Priority #1`) and the campaign's minutes to spare as of the last refresh, or the minutes it is short when its tightest drop already cannot finish. The ranking itself is unchanged and no single synthetic score is sent: the order is several keys, and one number would be a second copy of it.

## v0.11.0

- The dashboard shows the priority queue: the campaigns that can be earned right now, in the order the miner works through them, capped at ten rows with the rest linked to the inventory. The order comes from the engine's ranking, so the page never sorts a second copy of it; a campaign the miner holds while another ranks above it keeps its place and wears the `Mining` badge, and a manual pick wears `Manual`, so the list and the campaign card cannot disagree. When the mined campaign is not the first of the ranking, its row also names why the last pick kept it: a manual pick, no live channel for the top campaign, a slack margin too small to switch, or a deadline that does not end earlier. The queue rides the five-second status poll, so a row carries only the fields it draws and no drops or channels.
- A campaign that names its channels is asked about a whole batch of them. A scan asked about the first four of a white-listed campaign's channels and a channel pick about the first six, so a campaign whose only channel on air stood behind that cut read as stranded: the drop stopped at the minutes it had, the log said the white list was offline, and the time ran out on a reward a live channel was paying for. One ask now covers twenty channels, which is one request's batch, and the warning a stranded campaign writes names the size it asked about (`none of the first 20 of 37 white-listed channel(s) were live`), so a cut list is visible instead of silent.

## v0.10.0

- A game name on the games page opens its Twitch category. The names in the priority list and in the game list were text, while the same name on an inventory card already opened the category. One component builds that link now (`GameLink`), so the inventory card, the games page and the channel hint cannot drift apart, and a game Twitch gave no slug for stays text that goes nowhere.
- Every channel name on the dashboard opens its stream. Only the row of the channel being watched was a link: the other names were text, because the whole row used to be the button that switched to them, and a link cannot live inside one. The switch control now stands beside the name, so a tap on the name watches on Twitch in a new tab and a tap on the control moves the miner, in every row.
- The development runtime is declared once. `package.json` carried a second copy of the Node version in `devEngines`, pinned to one patch, and npm enforced it on every command, `npm ci` included: the two workflows still asked for `26`, the runner installed 26.13.1, and npm answered `EBADDEVENGINES` before the install step, so every push after that pin failed. The pin is gone, `engines.node` says which Node a contributor may use, and a test holds each workflow's choice inside that range.
- The account list is a view of the settings page, and a phone carries five destinations. Six did not fit the 320-pixel tab bar: `Dashboard` was already three pixels short. One page now answers both halves of the question, how the miner works and who it mines for: `/settings` opens the mining settings, and a switch at the top opens the accounts view, where an account is added, renamed, deleted and signed in, with the ban-risk warning over the list. `/accounts` still answers by sending a reader to that view, so a bookmark works. An install with no account no longer redirects away from the settings page: it opens it on the accounts view, which is the one that can add an account.
- A line of the log is a line. On a phone one warning of three sentences wrapped into four lines, so two hundred lines of output ran for several screens and none of them could be scanned; every line is now one row that ends in an ellipsis, and a tap opens the whole message. A search opens the lines it matched, because the words that matched may be the ones the line ends before.
- The ranking measures the minutes of grace a reward has, not the ratio. Under "Tightest schedule" the miner divided the time left by the minutes a drop still needed, so a reward 216 minutes into 240 with a 160-minute window left (136 minutes of grace) ranked behind one whose tightest drop had 466, and the miner left a nearly finished reward for a loose one. A drop's slack is now the minutes before its window closes less the minutes it and the drops it waits behind still need, a campaign is its smallest slack, and the smallest ranks first, so the reward closest to being lost is the one worked on. A switch to another campaign now needs a real difference in minutes rather than a fifth of a ratio, because two campaigns that both have room are worth the same to the miner.

## v0.9.0

- A drop whose remaining minutes no longer fit before its window closes is no longer mined. A campaign could rank first because its window was almost over and still need more hours than it had left, so the miner spent the rest of the window on a reward that could not arrive, and the campaign it held kept a feasible one waiting behind it. Such a drop is skipped now, a held or picked campaign that cannot finish is released to the ranking, the dashboard and the inventory mark it as `Cannot finish`, and the log names the campaign, the game and the two numbers once, so a switch away from a campaign is never silent.

## v0.8.0

- The account list keeps the name it is named by. On a phone the row gave its three actions their width first and the name took what was left, so a list of accounts read `Second a…` and `d…`; the name keeps a column of its own now, and the actions move to the line under it.
- The priority rows and the log header keep their words at 320 pixels. Three move buttons squeezed a game name to `Counter-Strik…`, and the four controls of the log header left its state a few pixels, so both put the controls on a second line when the first cannot hold them.
- The phone tab bar spells every destination at 320 pixels. Two pixels of side padding on each item left `Dashboard` three pixels short, and the name ended in an ellipsis.
- The progress bar reads the accent role from the stylesheet instead of a hex typed into `app.tsx`, which was the light accent at every scheme and could not follow the reader's choice.
- The claim tally under the current campaign no longer paints over the card's rounded corners. A row or a footer that carries a background to the card's edge is square, so a card now clips its own children and every card gets the same corner, instead of each page adding the clip to its own card.
- The header keeps the pages in the row at every width. Six labels beside the mark, the search, the access badge, the colour scheme, the language and the account did not fit, so the whole navigation disappeared below 1280 pixels and a laptop opened a drawer to change the page. The pages now stand in the row from 768 pixels, with their mark alone until 1024 and their name from there, and the rest moved into one panel behind the account mark: which account, the language, the colour scheme, the way out and the search. Nine controls became four.
- On a phone the pages move under the thumb. Below 768 pixels the destinations are a tab bar at the bottom edge, each with its mark and its name, carrying the room a gesture bar needs and marking the page you are on, so a phone reaches any page in one tap instead of a menu, two.
- The interface has a dark scheme. Every colour role is now one `light-dark()` pair declared once in `resources/css/app.css`, so a role cannot have a value in one scheme and a hole in the other, and the roles the pages used to type as a palette value (`stone-*`, `sky-*`, `text-white`) are gone. The reader picks light, dark or the device's own choice with a switch beside the language switch, in the header and in the phone menu. The choice travels in a cookie and the server writes it on `<html>` before the first byte, so a reader who picked dark never sees a light frame while the scripts load.
- The scheme cookie is plain text, not encrypted, so the server can read it while it draws. A cookie the cookie middleware cannot decrypt is dropped from the request rather than passed through, so a plain cookie the middleware does not know arrives as no cookie at all, and the page would always draw the device's choice.
- The quietest ink is readable in both schemes. `ink-faint` was the one role a small grey label could fall under 4.5:1 with and not look broken: it measured 2.76:1 on the page and 2.89:1 on a card in the light scheme. Its light value now measures 4.75:1 on the page and 4.96:1 on a card, and its dark value 6.47:1 and 5.79:1.
- The minutes left of a campaign no longer count a drop Twitch already granted. A zero-minute reward arrives with no minutes to watch, and the drop count read it as done while the sum of what is left read it as owed, so the inventory showed a campaign at "1/2 drops" beside "0m to watch" and the miner could rank it as work still to do. One question now decides when a drop is done, and the count, the minutes and the page all ask it.
- The channel list on the dashboard answers what its game is worth: hovering a game name shows the campaigns that game can still pay out, with drops, minutes left and a progress bar. The name opens Twitch's game page, and a game without a slug stays plain text, so a phone that cannot hover loses nothing.
- A save on one part of the settings no longer undoes another. A save names the fields a person changed and the app wrote every field back, so the language the interface saves by itself when it is switched on any page reverted to the old one under a slider saved at the same moment, and two open tabs lost whichever field was written first. One save now reads, changes and writes the stored settings as one step.
- An account list keeps one default account while accounts are added and deleted. The flag a create decides and the account a delete promotes were each read on their own, so two calls at once could mark two accounts as the one the interface opens, or none: with none, every page redirected to the Accounts page and every settings call answered 404 until one more account was added. The flag is now settled together with the insert and the delete.
- The first access token is handed out once. Two creations at the same moment on an open miner were both the first one: both were forced to admin, both logged as the address that closed an open miner, and a caller who asked for a guest token received an admin one. The decision and the insert are now one step.
- The games page shows each game's cover, and a cover now costs the pixels it draws. The stored address carries no size, so one picture could serve a card, a row and a phone; asked that way the CDN answers the 600x800 original, 572 KB for one cover, and a page of a hundred games would have fetched tens of megabytes over a phone connection. A cover asks for twice the box it fills, 96x128 for a 48x64 box, which measured 4.7 KB, and it loads when it is scrolled to. One component draws the cover of a game, a card and a campaign, so the two hand-written sizes in the inventory and the dashboard are gone, and a game with no art keeps an empty box instead of a broken picture.
- The tightest schedule reads each drop instead of the campaign. A drop closes on its own window, so a campaign that runs for a week can hold a drop that ends in half an hour. The ranking measured that drop against the campaign's end, called it ten days loose, and the miner worked on another campaign until the drop was gone. It also measured a campaign by its cheapest drop, so ten hours of watching behind a ten-minute reward ranked as the loosest schedule in the inventory. The schedule is now the tightest of the campaign's drops, each against its own deadline.
- "Only priority games" no longer replaces the ranking. The scope and the strategy were one stored value, so turning the scope on wrote `priority_only` and the interface fell back to its default. A person who had picked "Ending soonest" found "Tightest schedule" after switching the scope on and off again, and inside the scope the order was always by deadline. They are two settings now, and an install that still holds the old value keeps mining only its priority games. Inside the scope the priority list decides the order between games, and the ranking orders the campaigns of one game.
- The dashboard's five-second status call no longer copies the whole inventory to answer. The campaign list has its own call, so every poll rebuilt a copy of every campaign and drop for a field nothing read: on a large inventory that was a third of a millisecond and a copy of every drop, twelve times a minute, per open page. The status call now answers from the same state without the inventory, and the channel list reads the watched channel the same way.
- The inventory poll carries the allowed channels as names. A campaign can name hundreds of channels, and the card prints them as one truncated line: the answer sent a channel object, with a game inside it, for each one. The names travel in `allowed_channels`, and the channel list on the dashboard sends the game's name and slug rather than every field of the game, on each of up to two hundred channels, every five seconds.
- The inventory list keeps its order between two polls. Campaigns that end at the same minute were ordered by nothing, and the list is rebuilt from a map on every refresh, so those rows could change places while a page was open, and the dashboard's preview could name a different three. A campaign that runs now comes first, then the one that ends first, and the campaign's ID decides when two end together. The page no longer sorts the list it is given, so the rule lives in one place.
- An event's drops are found again. The scan asked each channel of a game whether it lists the campaign, and Twitch does not name an event campaign per channel. A category with hundreds of live channels answered "nobody streams this", so the drops of The Game Awards sat at the minutes already earned while the miner worked on another game, and nothing said why. The directory request now asks what the site's own directory asks, drops enabled and co-streams included. A channel it returns is trusted, and a campaign of the ranking that a scan leaves with no channel writes a warning that names it.
- The available drops check says what it can cost. It decides only the channels a campaign names, and Twitch does not list every channel that can earn a campaign, so the check can leave one with no channel at all. The settings page shows a warning that says so, beside the switch and before it is flipped, and points at the log. The warning a scan writes about such a campaign now waits for the second scan in a row, so one empty moment is not an alarm, and it names what left nothing: the directory, the white list, or the check.
- A campaign that names the channels it can be earned on is only watched on one of them. The directory search that finds a live channel beyond the white-list request could return a channel the list does not name, and watching it earned nothing while the dashboard said the campaign was being mined.
- An access token can be given a new text without making a new token. A copy of a token pasted somewhere it should not be stays valid as long as that token exists, and revoking it meant naming a new token again, with a new creation date and a sign-in on the device that holds it. The row now keeps its label, its role and its date, and the old text stops working the moment the new one is made, which the token's row in the settings page does after one confirmation and shows the new text for copying.
- The game name on an inventory card opens that game's page on Twitch, in a new tab. It is the page the dashboard already opened from a channel's game name, and a game Twitch gave no address for stays text that goes nowhere. The name keeps its one line, its colour and its place, so the card's height does not change.
- The dashboard shows the cover of a game beside each of its channels and each of its recent claims. Both rows carry only a game's name, so the art comes from the campaign list the page already polls, without a new request, and it asks the CDN for a row's pixels instead of a card's, so a hundred channel rows stay small. The cover keeps its place at the start of the row and the row keeps its height, and a game the inventory no longer lists keeps an empty box instead of a broken picture.
- A claimed reward shows its own image on the dashboard. The picture is joined from the inventory the miner already downloads as the row is read, so nothing new is stored, and a reward that inventory does not name keeps the game's cover it drew before. A reward's image is served from a directory that does not resize, so it is asked for as it came, unlike a game's cover.
- A drop row shows the image of its reward. Every drop of the current campaign card and of an inventory card wears its reward's own picture, small, at the start of the row: a drop can carry several and the first one stands for the row. The picture comes from the list the page already holds, so there is no new request, and it loads when it is scrolled to. A drop with no image keeps an empty box, so the names in one list still start in the same place.
- The dashboard says what is being mined in one card. The state, the channel it is watched on and the two controls were a strip above the campaign's own card, and on a phone the card that said what the account was earning sat one screen below the card that said whether it was running. They are one card now: the state and the controls first, the campaign and its drops under them, the claim tally last. A stopped account, a signed-out one and one with no campaign keep the same card, with the empty state between the controls and the tally.
- A campaign's drops are listed in the order of the minutes they need, and a drop's own name decides between two that need the same, instead of the order Twitch happened to send them in.

## v0.7.1

- A claim that finishes a campaign no longer stops the miner for the rest of the interval. The claim arrives on the websocket's goroutine and cleared the campaign along with the drop, so the mining loop saw no campaign at all, idled thirty seconds at a time, and did not reach the next campaign of the ranking until a refresh ran. The engine now moves to the best campaign the ranking still offers, and reads the campaign it is mining from the inventory the claim just rewrote.
- A claim that lands during a refresh is no longer mined again. The inventory was fetched before the claim, so its copy of the granted drop still said the drop was earnable, and the ranking offered a campaign the miner could not earn from until the next interval ended. A refresh now writes the claims it recorded while the inventory was in flight back onto that inventory before it ranks it.
- The silent-beat streak is written under the engine's mutex. A manual channel switch comes from an HTTP handler and clears the streak while the mining loop counts it, which was a data race on one counter and could lose a switch's reset.

## v0.7.0

- Each account has its own device ID. Every account of one install used to send the same `X-Device-Id` to Twitch, so Twitch saw one device behind all of them; the ID is now minted for the account the first time it asks, and kept in that account's settings. The install-wide row is dropped on upgrade, so the ID an account sends is new once, and no account inherits the shared one.
- The accounts of one install no longer start their refresh in the same second. Each account waits its own share of the interval before its first inventory: seven seconds per account, taken inside the interval. The offset only moves the start; every account still refreshes at the interval it is set to, and an account with no offset refreshes at once, as before.
- The settings section that every account shares says so. It is now titled "This machine and its network", and each of its rows carries a "Shared by every account" badge, so the sharing is visible on the row instead of only in the hint under the title.

- The footer names the version of the binary that served the page, so a screenshot or a bug report carries the build it came from. The number is the one the release stamps into the binary; the interface writes no copy of it.
- A refresh asks Twitch fewer questions, several at a time. One scan walked its games and its batches one request after another, and the inventory asked for campaign details ten at a time, so a large account paid sixteen round trips in a row; the scan now keeps eight requests in flight and the details travel twenty campaigns per request, several of those requests at once. Only the requests are concurrent: every answer is still assembled, filtered and ranked where it was, and the batches are joined in the order they were cut, never in the order they arrive, so the same inventory builds the same campaign order and the same tracked set. The client's rate limit still paces every request at 5 per second, so Twitch is asked no faster than before.

- A claimed drop no longer leaves the channel idle. Twitch needs 4 to 20 seconds to move a channel to its next drop, and only a new watch payload starts it, so the miner now sends one 4 seconds after the claim, and only while it is still watching the same channel. Before this, the next drop began whenever the mining loop's next beat fell, which could be most of a minute later.
- A refresh scans only the campaigns that can pass a minute within the hour. The scan's list is now the ranked campaigns that can progress inside that window, so a campaign whose drops are all later cannot cost the refresh a directory walk; the ranking, the dashboard and the campaign pick still show every earnable campaign.
- The checks a refresh spends most of its time on now travel in batches. One scan asked Twitch about every candidate channel in a request of its own, and a large account paid 44 to 46 seconds for it; the available drops check now carries twenty channels per request and reads each answer by the channel ID Twitch sends back, so the same scan costs a handful of requests. A channel Twitch refuses inside a batch no longer costs the scan: it is left out, named in one warning line, and the rest of the tracked set stands.
- The log page copies the lines you are looking at. The button beside Clear view hands the filtered output to the clipboard, oldest line first, one line per row, with the level spelled out the way the server's own log spells it, so a bug report carries the same words the miner wrote.
- The miner can write its whole log to the process log. Warnings and errors of the system already reached it, but every account's own lines stayed in memory and died with the process, so a server without an open browser had no record of what the miner did. Set `TDMGO_LOG_LEVEL=call` and every line goes to the same file, with the account named on each line when several run at once. The default keeps warnings and errors, so the fail2ban filter, the pm2 log file and the rotation you already run read what they did before.
- `./tdmgo access:reset` is the way back in when no copy of a token's text is left. It deletes every token and prints how many, and the miner is open to whoever can reach it from that moment, without a restart: the guard reads the token table on every request. Create a new token immediately, because it becomes the admin token.
- A campaign takes the miner over only when a channel can actually play it. A game whose campaign ended soonest used to win the ranking every refresh and then lose its channel pick, because the scan found no live stream for it: the miner left the drop it was watching mid-way, and the dashboard named a campaign it was not mining. The scan now runs before the ranking, and a campaign without a live tracked channel no longer takes over.
- The log says which channel a switch leaves. One line names the old channel, the new one, and the campaign that moved the miner, so a report shows where the minutes were going.
- A refresh asks each channel once whether it pays out a game's campaign, instead of once per campaign. The available drops check is a fact about the channel, and it ran for every campaign on the same three channels; the scan now shares one answer, which is the part of a refresh that still took most of a minute.
- A refresh asks each game's directory once instead of once per campaign. A game with two ranked campaigns cost two directory calls, and the directory is most of a refresh's time; the campaigns of one game share the same channels, so they now share one answer.
- A refresh no longer pauses the watch. The playlist payload comes from a beat goroutine whenever the mining loop has been busy for more than 25 seconds, so fetching 155 campaigns no longer cuts the minute Twitch counts into silence. The mining loop still makes every decision; only the payload moved.
- A channel that stops reporting drops is left for another one. A refresh used to restart the silent-beat count and pick the same channel again a minute later, so the miner could sit on a channel Twitch was not counting, repeat the same warning, and never reach the rule that gives up on it. The count now survives a refresh, and a channel it gives up on stays out of the pick for ten minutes, unless no other channel can earn.

## v0.6.0

- The dashboard gives the drop in progress the room it needs. The claim counters close the campaign card, the channel list shows four channels with the rest one click away, and the known-games card is gone: the Games page already lists every game, and the block pushed the claims off a phone screen. The page is 1319px tall on a phone instead of 1995px.
- The name of the channel being mined opens that channel's Twitch page in a new tab. A row that switches to another channel keeps its name as text and a `Switch` button of its own, so one place on the list never does two different things.
- The recent claims fold the way the channels do, and both read one control and one pair of words.
- A heartbeat and a claim read as how long ago they were, with the exact time in a title. A claim row shows the game under the reward instead of in a column that cut its name in half.
- The minutes left above the campaign come from the drop being mined, not from a second sum over the list, so the number and the bar cannot disagree. A campaign with no drop running says nothing rather than `0m to watch`.
- The log page keeps its toolbar to three short rows on a phone, and the clear button is its icon alone until there is room for the word. Four stacked controls used to take 400px before the first line of output.
- Every control answers the pointer. Tailwind v4 stopped giving a button the pointer cursor and the interface had no rule of its own, so every pressable thing showed the arrow; a control that refuses a press still shows it.
- A badge no longer makes its row a pixel taller than the one beside it, so the channels and the recent claims line up down the page.
- Data has a face of its own. JetBrains Mono draws a count, a duration, a log line, an identifier and a slug; names, labels and prose stay in Instrument Sans.
- Every page names itself in the tab, and the name follows the language switch. A bookmark, a history entry and a shared link used to read as a bare address.
- The interface asks the server where each page lives. A path is written once, in the route file, instead of in every link and the command palette.
- One client may call the JSON API 120 times a minute. The open tab polls it and a page load costs a handful of calls, so the limit is far above normal use and still bounds a loop left running in one tab. The log stream keeps its long connection out of the count.
- A stop signal ends every mining loop before the process exits, so the log says why the miner stopped and Twitch sees the connection close instead of a client that went quiet.
- A claim is stamped and counted by the application clock, so a test can move a day and the count follows.
- The framework moves to v0.3.0. A refused cross-site write still answers `403`, and an unknown path now answers `404` for every method instead of running the page fallback, so a stray form post no longer reaches a page that never handled it.
- The hourly `inspire` command is gone. It was the framework's sample command, and it wrote a quote into the log every hour.

## v0.5.2

- The dashboard's current campaign stays put. A refresh used to re-rank from scratch, so two campaigns with similar deadlines swapped places every minute, and a busier stream going live could move the miner to another game even when the priority list did not ask for it. The miner now keeps the campaign it is earning from until it finishes, a game higher in the priority list takes over, or the low-availability mode finds one at least a fifth tighter. Viewers only choose a channel inside the campaign.
- A manual channel switch holds its campaign across refreshes instead of being re-ranked away a minute later.
- Campaigns with identical ranking values now rank by ID, so the order no longer changes with the inventory map.
- The Accounts page warns that running several accounts at once multiplies the Twitch traffic from one connection, which Twitch can treat as ban evasion.

## v0.5.1

- A full channel set no longer puts more than 50 topics on one connection. Twitch accepts the extra topics and then sends nothing for them, so the channels past the limit lost their stream events without an error in the log.
- The dashboard draws each drop once. The campaign card lists every drop of the campaign and marks the drop being mined, so the minutes and the name no longer appear twice, and the drops still locked behind the current one are visible.
- The minutes above a campaign say what they count: `2h 17m to watch`, not `2h 17m left`. A campaign with six days to run read as two hours to go.
- The channel list on the dashboard shows eight channels and offers the rest, the way the game list does. A real account tracked twenty-three and pushed the page to 1963px.
- A button label no longer breaks onto two lines on a phone. A long game name shortens instead, so `切换` stays one word.
- A section label keeps its Chinese characters together. Letter spacing and capitals make Latin text read as a label, and there they pulled the two characters of `频道` apart.
- The page names its language on the `html` element, so a screen reader reads a Chinese page with a Chinese voice. Switching the language updates it without a reload.
- Chinese text falls through to a Chinese face the app names instead of whichever one the system picks, and the unused serif font is no longer downloaded.
- Removed the parts nothing calls: three device-login requests the server answered with 404 since the browser sign-in replaced them, one type only those used, twenty-four messages in both languages that no page names, and a user helper no code reaches.

## v0.5.0

Breaking: a pasted cookie jar is no longer accepted. The sign-in takes a Twitch access token, or the address a browser sign-in lands on. An upgrade keeps every account signed in; it copies the token out of each stored jar and drops the jar table on the first start.

- Signing in with Twitch works again. Twitch's device-code grant is issued only to its mobile web client, and GraphQL refuses the token that grant returns, so that flow could never sign an account in. Settings now opens Twitch's login page in a browser, and the sign-in takes the address it lands on.
- A sign-in stands open on the Settings page while an account is signed out: three numbered steps, the field, and the button. Signed in, replacing the token stays behind one click.
- The stored credential is the token, in a table of its own (`account_tokens`), instead of a whole aiohttp jar read from another tool.
- `POST /api/cookies` became `POST /api/sign-in`, with `{"token": "…"}`. The per-account route is `POST /api/accounts/{account}/sign-in`, `cookie_jar` in the status payload became `signed_in`, and diagnostics reports `sign_in` with no byte count.
- Deleting an account revokes its token at Twitch, so the session ends instead of the credential living on in a backup. A failed revoke is logged and does not block the delete.
- Deleting the last account says what that means: the miner goes back to the setup it ships in. It used to promise that the oldest remaining account would become the default, with no account left to take it.
- With no account, the header and the command palette offer only the account page. Every other section is scoped to an account and sends a visitor without one there anyway, and the mining actions had nothing to act on.
- The allowed-channel line on an inventory card shows the channel names. Two of Twitch's answers name a channel differently, and the reader only knew one spelling, so the line read `Allowed channels: , , , ,`.
- The dashboard button stops and starts mining, and a stopped account stays stopped after a restart. The state reads `stopped` instead of `paused`.
- The Access panel says a miner is open only when it is: one warning line inside the card, instead of a badge above an empty head that read "sign-in required" to everyone who could already see the token list.
- A log line on a phone gives its message the full width, and a token row on the Access panel stacks instead of squeezing its dates into a narrow column.
- A switch, a footer link and the sign-out link now take a finger tap.
- A duration reads in the interface's own units, so Chinese shows `2 小时 15 分钟`.
- A field marks keyboard focus with its own border and a soft halo instead of the browser outline, which drew a purple frame outside the field.
- The command palette no longer opens with a blank band under its field.
- The account summary reads with one separator. A Chinese reader used to see `挂机·新账号`, with the point in two places.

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
