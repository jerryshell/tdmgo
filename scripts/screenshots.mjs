// Capture the README screenshots from the running application.
//
// Run it as `node scripts/screenshots.mjs`, with the app answering on
// http://127.0.0.1:8000 and the interface language set to English. It replaces
// every mention of the signed-in account, refuses to write a frame that still
// shows one or that renders Chinese, and compresses each frame to a size a
// README can carry.
//
// The account name is read from /api/status, never written down here, so this
// file holds no identifier of a real account.

import { spawn } from 'node:child_process';
import { execFileSync } from 'node:child_process';
import { mkdirSync, statSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const PORT = 9333;
const BASE = 'http://127.0.0.1:8000';
const OUT = 'docs';

// 1x frames of 128 colors. A README image has to stay small, and a flat
// interface loses almost nothing at this setting.
const SCALE = 2; // captured sharp, halved afterwards
const COLORS = 128;
const MAX_BYTES = 60 * 1024;

// A viewport, not a page: the inventory runs to thousands of pixels and the
// result would be an unreadable strip. Each shot is what a person sees before
// scrolling.
const shots = [
    { name: 'screenshot-dashboard', url: '/', width: 1440, height: 900 },
    { name: 'screenshot-inventory', url: '/inventory', width: 1440, height: 960 },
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
    const status = await fetch(`${BASE}/api/status`).then((r) => r.json());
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
    await client.send('Emulation.setScrollbarsHidden', { hidden: true });

    for (const shot of shots) {
        await client.send('Emulation.setDeviceMetricsOverride', {
            width: shot.width,
            height: shot.height,
            deviceScaleFactor: SCALE,
            mobile: shot.width < 600,
        });

        await client.send('Page.navigate', { url: BASE + shot.url });
        await sleep(3500);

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
    chrome.kill();
    // Chrome cleans its own profile on exit, and a failed remove must not hide
    // the result of the capture.
    try {
        rmSync(profile, { recursive: true, force: true });
    } catch {
        // Nothing to do: the profile lives in the temp directory.
    }
}

if (failed) process.exitCode = 1;
