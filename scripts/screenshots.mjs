// Capture the README screenshots from the running application.
//
// Run it as `npm run screenshots`. It reads the application on
// http://127.0.0.1:8000 with the interface language set to English. It replaces
// every mention of the signed-in account, refuses to write a frame that still
// shows one or that renders Chinese, and compresses each frame to a size a
// README can carry.
//
// The frames are captured against the production install with an admin token.
// A guest token is refused, because a guest sees the read-only interface: the
// controls are disabled and the frames show a miner nobody can drive. An open
// install, one with no token at all, is accepted, because then everyone is the
// admin. The token is read from the environment, never written down here, and
// the script holds no identifier of a real account: the account name comes from
// the application.
//
// A frame must show something. The script refuses one with fewer than three
// loaded images or fewer than two hundred characters of text, because a page
// still loading, a signed-out redirect or a list of empty cover boxes is not a
// screenshot of the interface.
//
//   ACCESS_TOKEN=tdmgo_admin_… npm run screenshots

import { createHash } from 'node:crypto';
import { spawn } from 'node:child_process';
import { execFileSync } from 'node:child_process';
import { mkdirSync, statSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const PORT = 9333;
// Where the application under capture answers. A copy with its own database is
// the normal target, because a capture must not depend on the live install.
const BASE = (process.env.BASE_URL ?? 'http://127.0.0.1:8000').replace(/\/$/, '');
const HOST = new URL(BASE).hostname;
const OUT = 'docs';

// The token the run signs in with, and the cookie name the guard looks for.
const TOKEN = (process.env.ACCESS_TOKEN ?? '').trim();

// What a frame has to show. A cover that never loaded and a page that never
// rendered both pass every other check, so these two numbers refuse them.
const MIN_IMAGES = 3;
const MIN_TEXT = 200;
const COOKIE_NAME = 'tdmgo_access';
const COOKIE_VALUE = createHash('sha256').update(TOKEN).digest('hex');

// 1x frames of 40 colors. A README image has to stay small, and a flat
// interface loses almost nothing at this setting: the covers are a few dozen
// pixels wide, so the palette is spent on the page, not on the photographs.
// 64 colors put the inventory frame 4KB over the budget, and 40 brings it to
// 52KB while 32 saves only one more.
const SCALE = 2; // captured sharp, halved afterwards
const COLORS = 40;
const MAX_BYTES = 60 * 1024;

// A viewport, not a page: the inventory runs to thousands of pixels and the
// result would be an unreadable strip. Each shot is what a person sees before
// scrolling, at a frame a desktop or a phone actually has: 1920x1080 is the
// screen most desktop readers have, 390x844 the iPhone. The page continues past
// a desktop frame and scrolls under a phone's, so a card may cross the bottom
// edge; that is what a reader sees, not a broken picture. A dashboard carrying
// one drop and one carrying six differ by 350px, so the height is the screen's,
// not the content's.
const shots = [
    { name: 'screenshot-dashboard', url: '/', width: 1920, height: 1080 },
    { name: 'screenshot-inventory', url: '/inventory', width: 1920, height: 1080 },
    { name: 'screenshot-mobile', url: '/', width: 390, height: 844 },
];

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function openTarget() {
    const list = await fetch(`http://127.0.0.1:${PORT}/json/list`).then((r) => r.json());
    const socket = new WebSocket(list.find((t) => t.type === 'page').webSocketDebuggerUrl);
    await new Promise((resolve, reject) => {
        socket.onopen = resolve;
        socket.onerror = reject;
    });

    let id = 0;
    const pending = new Map();
    socket.onmessage = (event) => {
        const msg = JSON.parse(event.data);
        const call = pending.get(msg.id);
        if (!call) return;
        pending.delete(msg.id);
        if (msg.error) {
            call.reject(new Error(JSON.stringify(msg.error)));
        } else {
            call.resolve(msg.result);
        }
    };

    return {
        send: (method, params = {}) =>
            new Promise((resolve, reject) => {
                const callId = ++id;
                pending.set(callId, { resolve, reject });
                socket.send(JSON.stringify({ id: callId, method, params }));
            }),
        close: () => socket.close(),
    };
}

/** The text that identifies the account, read from the application. */
async function secretsToHide() {
    const response = await fetch(`${BASE}/api/status`, {
        headers: TOKEN === '' ? {} : { Authorization: `Bearer ${TOKEN}` },
    });

    if (response.status === 401) {
        throw new Error('the miner needs a token; run it as ACCESS_TOKEN=… npm run screenshots');
    }

    const status = await response.json();
    const login = status.login ?? '';
    const account = status.account?.name ?? '';

    const pairs = [];
    if (login) {
        pairs.push([login, 'demo']);
        pairs.push([login.replace(/^./, (c) => c.toUpperCase()), 'Demo']);
    }
    if (status.user_id) pairs.push([String(status.user_id), '0000000']);
    // The account's label is what a person called this account, and it can be
    // their own name. A frame is a public README, so it reads `demo` as well,
    // and the audit below refuses a capture where it survived.
    if (account) {
        pairs.push([account, 'demo']);
        pairs.push([account.replace(/^./, (c) => c.toUpperCase()), 'Demo']);
    }

    return { pairs, login };
}

function scrubScript(pairs) {
    return `(() => {
        const pairs = ${JSON.stringify(pairs)};
        const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
        const nodes = [];
        while (walker.nextNode()) nodes.push(walker.currentNode);

        for (const node of nodes) {
            let text = node.nodeValue ?? '';
            for (const [from, to] of pairs) text = text.split(from).join(to);
            if (text !== node.nodeValue) node.nodeValue = text;
        }

        // The avatar fallback is the first letter of the login.
        for (const el of document.querySelectorAll('[data-slot="avatar-fallback"]')) {
            el.textContent = 'D';
        }
    })()`;
}

/** True when the frame shows an identifier, or the interface is not English. */
function auditScript(pairs) {
    return `(() => {
        const page = document.body.innerText;
        const leaked = ${JSON.stringify(pairs.map(([from]) => from))}.filter((s) => s && page.includes(s));

        // Only the chrome is checked, never the content: a Twitch channel name
        // or a campaign title can be Chinese while the interface is English.
        // The language switch is left out of the scan, because it names each
        // language in its own script by design.
        const copy = document.querySelector('header').cloneNode(true);
        copy.querySelectorAll('[role="group"]').forEach((el) => el.remove());
        const chrome = copy.textContent;
        const english = chrome.includes('Dashboard') && !/[\\u4e00-\\u9fff]/.test(chrome);

        const images = [...document.images].filter((img) => img.naturalWidth > 0).length;
        const text = document.body.innerText.replace(/\\s+/g, '').length;

        return JSON.stringify({ leaked, chinese: !english, images, text });
    })()`;
}

/** Wait until every image on the page has finished loading.
 *
 * A fixed sleep is a guess, and it guessed wrong: a campaign's box art finishes
 * after the rest of the page, so a frame could capture a card with an empty
 * slot where its cover belongs. The wait follows the images themselves: an
 * image the layout has already painted reports complete, and one still in
 * flight resolves its own load or error. A wait that never settles is still
 * bounded, so a broken image cannot stop the capture. */
async function settleImages(client) {
    const expression = `(async () => {
        const pending = [...document.images]
            .filter((img) => !img.complete)
            .map((img) => new Promise((done) => {
                img.addEventListener('load', done, { once: true });
                img.addEventListener('error', done, { once: true });
            }));

        await Promise.race([
            Promise.all(pending),
            new Promise((done) => setTimeout(done, 8000)),
        ]);

        // Decoding finishes after loading, and a frame taken in between shows a
        // blank rectangle where the image is. A cover below the frame is lazy,
        // never asked for, and its decode never settles, so this wait is bounded
        // as well: a long list would otherwise hold the capture open forever.
        await Promise.race([
            Promise.all([...document.images].map((img) => img.decode?.().catch(() => {}))),
            new Promise((done) => setTimeout(done, 8000)),
        ]);

        return JSON.stringify({ total: document.images.length, broken: [...document.images].filter((img) => img.complete && img.naturalWidth === 0).length });
    })()`;

    const result = await client.send('Runtime.evaluate', {
        expression,
        awaitPromise: true,
        returnByValue: true,
    });

    const { total, broken } = JSON.parse(result.result.value);
    if (broken > 0) console.warn(`images: ${broken} of ${total} did not load`);

    return { total, broken };
}

/** Halve the frame, drop to 128 colors, strip metadata, and say how big it is. */
function compress(file) {
    execFileSync('convert', [
        file,
        '-resize',
        '50%',
        '-strip',
        '-dither',
        'None',
        '-colors',
        String(COLORS),
        '-define',
        'png:compression-level=9',
        file,
    ]);
}

const profile = join(tmpdir(), `tdmgo-shots-${process.pid}`);
const chrome = spawn(
    'google-chrome',
    [
        '--headless=new',
        '--disable-gpu',
        '--hide-scrollbars',
        '--no-sandbox',
        '--no-first-run',
        `--remote-debugging-port=${PORT}`,
        `--user-data-dir=${profile}`,
        'about:blank',
    ],
    { stdio: 'ignore' },
);

let failed = false;

try {
    mkdirSync(OUT, { recursive: true });

    for (let attempt = 0; attempt < 60; attempt++) {
        try {
            await fetch(`http://127.0.0.1:${PORT}/json/version`);
            break;
        } catch {
            await sleep(250);
        }
    }

    // The capture is an admin's view of the interface. Ask the install itself:
    // a guest token answers 403 here, and an open install answers 200 because
    // it asks for no token at all.
    const tokens = await fetch(`${BASE}/api/tokens`, {
        headers: TOKEN === '' ? {} : { Authorization: `Bearer ${TOKEN}`, Accept: 'application/json' },
    });

    if (tokens.status !== 200) {
        throw new Error(
            `the frames are captured with an admin token; ${TOKEN === '' ? 'no token was given' : 'this token is not an admin'} (GET /api/tokens answered ${tokens.status})`,
        );
    }

    const { pairs, login } = await secretsToHide();
    if (!login) throw new Error('no account is signed in; sign in before capturing');

    const client = await openTarget();
    await client.send('Page.enable');
    await client.send('Network.enable');
    await client.send('Emulation.setScrollbarsHidden', { hidden: true });

    // Sign the browser in, and name the language English, so the frames do not
    // depend on a choice someone made in this profile earlier.
    if (TOKEN !== '') {
        await client.send('Network.setCookie', {
            name: COOKIE_NAME,
            value: COOKIE_VALUE,
            domain: HOST,
            path: '/',
        });
    }
    await client.send('Network.setCookie', {
        name: 'tdmgo_lang',
        value: 'en',
        domain: HOST,
        path: '/',
    });

    for (const shot of shots) {
        await client.send('Emulation.setDeviceMetricsOverride', {
            width: shot.width,
            height: shot.height,
            deviceScaleFactor: SCALE,
            mobile: shot.width < 600,
        });

        await client.send('Page.navigate', { url: BASE + shot.url });
        await sleep(3500);
        await settleImages(client);

        await client.send('Runtime.evaluate', { expression: scrubScript(pairs) });
        await sleep(400);

        const audit = await client.send('Runtime.evaluate', {
            expression: auditScript(pairs),
            returnByValue: true,
        });
        const { leaked, chinese, images, text } = JSON.parse(audit.result.value);

        if (leaked.length > 0) throw new Error(`${shot.name}: the account name is still on screen`);
        if (chinese) throw new Error(`${shot.name}: the interface is not English; set the language first`);

        // An empty frame is not a screenshot. A page that was still loading, a
        // redirect to the sign-in page and a list whose covers all failed look
        // the same to every other check.
        if (images < MIN_IMAGES) throw new Error(`${shot.name}: ${images} image(s) loaded, want ${MIN_IMAGES}`);
        if (text < MIN_TEXT) throw new Error(`${shot.name}: ${text} character(s) of text, want ${MIN_TEXT}`);

        const overflow = await client.send('Runtime.evaluate', {
            expression: 'JSON.stringify(document.documentElement.scrollWidth - window.innerWidth)',
            returnByValue: true,
        });
        if (JSON.parse(overflow.result.value) > 0) {
            throw new Error(`${shot.name}: the page is wider than the viewport`);
        }

        const { data } = await client.send('Page.captureScreenshot', { format: 'png' });
        const file = join(OUT, `${shot.name}.png`);
        writeFileSync(file, Buffer.from(data, 'base64'));
        compress(file);

        const { size } = statSync(file);
        if (size > MAX_BYTES) {
            failed = true;
            console.warn(`${file}: ${Math.round(size / 1024)}KB is over the ${MAX_BYTES / 1024}KB budget`);
        } else {
            console.log(`${file}: ${Math.round(size / 1024)}KB`);
        }
    }

    client.close();
} finally {
    // Chrome writes into its profile until it is gone, so the directory can
    // only be removed once the process has exited. A kill is a request, not a
    // wait: without the exit event the remove runs too early, Chrome recreates
    // the directory, and every run leaks one into the temp directory.
    let gone = new Promise((resolve) => chrome.once('exit', resolve));
    chrome.kill();

    await Promise.race([gone, sleep(5000)]);

    // A kill that asked is not a kill that worked: a run that hung before left
    // its browser and its profile behind, and every later run added one more.
    if (chrome.exitCode === null) {
        gone = new Promise((resolve) => chrome.once('exit', resolve));
        chrome.kill('SIGKILL');

        await Promise.race([gone, sleep(5000)]);
    }

    // A child Chrome left behind holds the directory for a moment, and a
    // removal that runs once fails on it. Three tries cover the flush.
    for (let try_ = 0; try_ < 3; try_++) {
        try {
            rmSync(profile, { recursive: true, force: true });

            break;
        } catch {
            await sleep(500);
        }
    }
}

if (failed) process.exitCode = 1;
