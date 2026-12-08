// Capture the README screenshots from the running application.
//
// Run it as `npm run screenshots`. It reads the application on
// http://127.0.0.1:8000 with the interface language set to English. It replaces
// every mention of the signed-in account, refuses to write a frame that still
// shows one or that renders Chinese, and compresses each frame to a size a
// README can carry.
//
// An install with access control on answers 401 to everything, so the run needs
// a token: pass one as ACCESS_TOKEN, and the script signs the browser in with
// it. The token is read from the environment and never written down here, and
// the script holds no identifier of a real account either: the account name
// comes from the application.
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
const COOKIE_NAME = 'tdmgo_access';
const COOKIE_VALUE = createHash('sha256').update(TOKEN).digest('hex');

// 1x frames of 128 colors. A README image has to stay small, and a flat
// interface loses almost nothing at this setting.
const SCALE = 2; // captured sharp, halved afterwards
const COLORS = 64;
const MAX_BYTES = 60 * 1024;

// A viewport, not a page: the inventory runs to thousands of pixels and the
// result would be an unreadable strip. Each shot is what a person sees before
// scrolling.
const shots = [
    // Tall enough to end on the bottom of the last card, so a frame is never
    // cut through a card: a half-drawn block reads as a page that failed to
    // load, which is the one thing a screenshot must not look like. The script
    // refuses a frame whose cards run past its height.
    { name: 'screenshot-dashboard', url: '/', width: 1440, height: 1200 },
    { name: 'screenshot-inventory', url: '/inventory', width: 1440, height: 1200 },
    // A phone's frame is the device's, not one the script picks: the page
    // scrolls under it, so a card crossing the bottom edge is what the person
    // sees, not a broken frame.
    { name: 'screenshot-mobile', url: '/', width: 390, height: 844, device: true },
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

    const pairs = [];
    if (login) {
        pairs.push([login, 'demo']);
        pairs.push([login.replace(/^./, (c) => c.toUpperCase()), 'Demo']);
    }
    if (status.user_id) pairs.push([String(status.user_id), '0000000']);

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
        const text = document.body.innerText;
        const leaked = ${JSON.stringify(pairs.map(([from]) => from))}.filter((s) => s && text.includes(s));

        // Only the chrome is checked, never the content: a Twitch channel name
        // or a campaign title can be Chinese while the interface is English.
        // The language switch is left out of the scan, because it names each
        // language in its own script by design.
        const copy = document.querySelector('header').cloneNode(true);
        copy.querySelectorAll('[role="group"]').forEach((el) => el.remove());
        const chrome = copy.textContent;
        const english = chrome.includes('Dashboard') && !/[\\u4e00-\\u9fff]/.test(chrome);

        return JSON.stringify({ leaked, chinese: !english });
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
        // blank rectangle where the image is.
        await Promise.all([...document.images].map((img) => img.decode?.().catch(() => {})));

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
        const { leaked, chinese } = JSON.parse(audit.result.value);

        if (leaked.length > 0) throw new Error(`${shot.name}: the account name is still on screen`);
        if (chinese) throw new Error(`${shot.name}: the interface is not English; set the language first`);

        const overflow = await client.send('Runtime.evaluate', {
            expression: 'JSON.stringify(document.documentElement.scrollWidth - window.innerWidth)',
            returnByValue: true,
        });
        if (JSON.parse(overflow.result.value) > 0) {
            throw new Error(`${shot.name}: the page is wider than the viewport`);
        }

        // A card the bottom edge cuts through reads as a page that failed to
        // load. That holds only for a frame whose height the script chose. Only
        // the last block on screen can be cut: the others end above it, and a
        // page longer than its frame is normal outside the frame. So the check
        // asks whether the lowest block a reader can see is whole.
        const cut = await client.send('Runtime.evaluate', {
            expression: `JSON.stringify((() => {
                const height = window.innerHeight;

                // Every card, not only the ones a heading introduces: the
                // inventory draws a card per campaign with no heading above it,
                // and those are the ones a frame is most likely to cut.
                const cards = [...document.querySelectorAll('section.rounded-2xl')]
                    .map((card) => {
                        const box = card.getBoundingClientRect();
                        const label = card.querySelector('h2, h3, p')?.textContent?.trim().slice(0, 40) ?? '';
                        return { name: label, top: Math.round(box.top), bottom: Math.round(box.bottom) };
                    })
                    .filter((card) => card.top < height && card.bottom > 0);

                if (cards.length === 0) return null;
                const last = cards.reduce((low, card) => (card.bottom > low.bottom ? card : low));

                // A card that ends within a couple of pixels of the edge is
                // whole on screen; one that ends past it is cut.
                return last.bottom > height + 1 ? last : null;
            })())`,
            returnByValue: true,
        });
        const truncated = shot.device ? null : JSON.parse(cut.result.value);
        if (truncated) {
            throw new Error(
                `${shot.name}: the lowest card is cut off at ${truncated.bottom}px, past the ${shot.height}px frame; raise its height`,
            );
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
    const gone = new Promise((resolve) => chrome.once('exit', resolve));
    chrome.kill();

    await Promise.race([gone, sleep(5000)]);

    try {
        rmSync(profile, { recursive: true, force: true });
    } catch {
        // Nothing to do: the profile lives in the temp directory.
    }
}

if (failed) process.exitCode = 1;
