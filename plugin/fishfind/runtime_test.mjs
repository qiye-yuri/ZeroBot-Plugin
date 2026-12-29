import { test } from 'node:test';
import assert from 'node:assert/strict';
import dns from 'node:dns';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import childProcess from 'node:child_process';
import http from 'node:http';
import { EventEmitter } from 'node:events';
import { Readable } from 'node:stream';
import { syncBuiltinESMExports } from 'node:module';
import { fileURLToPath } from 'node:url';

// No real DNS, HTTP upload, browser or OneBot in these regressions.
dns.promises.lookup = async () => [{ address: '203.0.113.10', family: 4 }];
const core = await import('./runtime/src/fish-find-chicken.js');
const { readImage, MAX_IMAGE_BYTES } = await import('./runtime/src/input.js');
const { queryImage, validateConfig } = await import('./runtime/src/query.js');
const { handleFishCommand, commandText } = await import('./runtime/adapters/onebot.mjs');
const { parseArgs } = await import('./runtime/bin/fish.mjs');
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+j5ioAAAAASUVORK5CYII=', 'base64');
const source = 'base64://' + png.toString('base64');
const calls = [];
let html = '<html></html>';
globalThis.fetch = async (url, options = {}) => {
  calls.push({ url: String(url), options });
  assert.equal(options.method, 'POST', 'unexpected unguarded download');
  return new Response(String(url).includes('litterbox') ? 'https://litter.catbox.moe/fixture.png' : html);
};
const cfg = { engines: ['saucenao'], cooldownSec: 0 };
const event = { user_id: 12345678, self_id: 10000, message: [{ type: 'text', data: { text: '/鱼鱼找鸡' } }, { type: 'image', data: { file: source } }] };
function fixture() {
  const sent = [];
  return { sent, onebot: async (action, params) => { sent.push({ action, params }); return { status: 'ok', retcode: 0 }; } };
}

test('chat cannot read a local file; CLI validates image bytes', async () => {
  const file = fileURLToPath(new URL('./runtime/LICENSE', import.meta.url));
  const f = fixture(); calls.length = 0;
  await handleFishCommand({ text: '/鱼鱼找鸡 ' + file, key: 'private:12345678', event, onebot: f.onebot, config: cfg });
  assert.equal(calls.length, 0);
  assert.match(JSON.stringify(f.sent), /不能指定本机文件/);
  await assert.rejects(readImage(file, { allowLocal: true }), /只接受/);
});

test('loopback, redirect source and non-image inline data rejected before upload', async () => {
  calls.length = 0;
  for (const url of ['http://127.0.0.1/a', 'http://[::1]/a', 'http://localhost/a', 'http://169.254.169.254/a']) await assert.rejects(readImage(url));
  await assert.rejects(readImage('base64://' + Buffer.from('not an image').toString('base64')), /只接受/);
  await assert.rejects(readImage('base64://%%%%'), /无效/);
  await assert.rejects(readImage('base64://' + 'A'.repeat(29 * 1024 * 1024)), /超过/);
  assert.equal(calls.length, 0);
});

test('inline images reach the decoded limit without overflowing the regexp stack', async () => {
  const data = Buffer.alloc(MAX_IMAGE_BYTES + 1);
  png.copy(data);
  const inline = size => 'base64://' + data.subarray(0, size).toString('base64');
  const image = await readImage(inline(MAX_IMAGE_BYTES));
  assert.equal(image.bytes.length, MAX_IMAGE_BYTES);
  assert.equal(image.mimeType, 'image/png');
  await assert.rejects(readImage(inline(MAX_IMAGE_BYTES + 1)), /超过20MiB/);
  for (const malformed of [source + 'A', source + '===', source.slice(0, -4) + 'A=AA', source.slice(0, -1) + ' ']) {
    await assert.rejects(readImage(malformed), /Base64无效/);
  }
});

test('CQ reply/at prefix recognized; quoted message scope checked', async () => {
  assert.equal(commandText('[CQ:reply,id=42][CQ:at,qq=10000] /鱼鱼找鸡'), '/鱼鱼找鸡');
  const sent = [];
  const onebot = async (action, params) => action === 'get_msg'
    ? { data: { message_id: 42, group_id: 999, message: event.message } }
    : (sent.push(params), { status: 'ok' });
  calls.length = 0;
  const result = await handleFishCommand({ text: '[CQ:reply,id=42]/鱼鱼找鸡', key: 'private:12345678', event: { ...event, message: '[CQ:reply,id=42]/鱼鱼找鸡' }, onebot, config: cfg });
  assert.equal(result.handled, true);
  assert.match(JSON.stringify(sent), /不属于当前会话/);
  assert.equal(calls.length, 0);
});

test('OneBot never sends a reply or starts a search for a mismatched destination', async () => {
  for (const [key, sourceEvent] of [
    ['private:456', event], ['group:555', event], ['private:12345678', { ...event, group_id: 555 }],
    ['group:555', { ...event, group_id: 777 }],
    ['group:555', { ...event, group_id: 555, message_type: 'private' }],
    ['private:12345678', { ...event, message_type: 'group' }]
  ]) {
    const f = fixture();
    calls.length = 0;
    await assert.rejects(handleFishCommand({ key, event: sourceEvent, onebot: f.onebot, config: cfg }), /会话/);
    assert.equal(calls.length, 0);
    assert.equal(f.sent.length, 0);
  }
});

test('OneBot honors the current group and ignores image data in a failed receipt', async () => {
  const group = { ...event, group_id: 555, message_type: 'group', message: '[CQ:reply,id=42]/鱼鱼找鸡' };
  for (const retcode of [0, 1]) {
    calls.length = 0;
    const sent = [];
    const onebot = async (action, params) => {
      if (action === 'get_msg') {
        return { status: 'ok', data: { message_id: 42, group_id: 555, message: '[CQ:image,file=fixture.png]' } };
      }
      if (action === 'get_image') return { status: 'ok', retcode, data: { url: source } };
      sent.push([action, params.group_id]);
      return { status: 'ok' };
    };
    await handleFishCommand({ key: 'group:555', event: group, onebot, config: cfg });
    assert.equal(calls.length, retcode === 0 ? 1 : 0);
    assert.deepEqual(sent, Array(retcode === 0 ? 2 : 1).fill(['send_group_msg', 555]));
  }
});

test('OneBot accepts a verified bot reply and rejects conflicting sender, target or receipt', async () => {
  const user = event.user_id, bot = event.self_id;
  const quote = { ...event, message: '[CQ:reply,id=42]/鱼鱼找鸡' };
  for (const [sender, peer, target, retcode, accepted] of [
    [bot, bot, user, 0, true], [bot, user, 0, 0, true], [user, user, bot, 0, true],
    [bot, user, 456, 0, false], [bot, 456, user, 0, false], [user, 456, bot, 0, false],
    [bot, user, user, 1, false]
  ]) {
    calls.length = 0;
    const data = { message_id: 42, sender: { user_id: sender }, user_id: peer, target_id: target, message: event.message };
    const onebot = async action => action === 'get_msg' ? { status: 'ok', retcode, data } : { status: 'ok' };
    await handleFishCommand({ key: 'private:' + user, event: quote, onebot, config: cfg });
    assert.equal(calls.length, accepted ? 1 : 0, JSON.stringify({ sender, peer, target, retcode }));
  }
});

test('sendOnMiss configuration actually controls final miss reply', async () => {
  for (const sendOnMiss of [false, true]) {
    const f = fixture();
    await handleFishCommand({ text: '/鱼鱼找鸡', key: 'private:12345678', event, onebot: f.onebot, config: { ...cfg, sendOnMiss } });
    assert.equal(f.sent.length, sendOnMiss ? 2 : 1);
  }
});

test('low-similarity Pixiv filtered by public query pipeline', async () => {
  html = '<div class="result"><div class="resultsimilarityinfo">10%</div><a href="https://www.pixiv.net/users/123456">artist</a></div>';
  const result = await queryImage(await readImage(source), cfg);
  html = '<html></html>';
  assert.equal(result.candidates.length, 1);
  assert.equal(result.accounts.length, 0);
  assert.match(result.text, /相似画作/);
});

test('config strictConsensus is retained unless CLI flag overrides it', () => {
  const args = parseArgs(['image.png']);
  assert.equal(validateConfig({ strictConsensus: false, ...args.overrides }).strictConsensus, false);
  assert.equal(parseArgs(['image.png', '--no-strict']).overrides.strictConsensus, false);
  assert.throws(() => validateConfig({ engines: ['invalid'] }));
  assert.throws(() => validateConfig({ maxAccounts: -1 }));
});

test('public URL reaches all URL engines, browserExe not discarded', async () => {
  const result = await core.reverseSearch(png, 'image/png', { engines: ['bing', 'yandex', 'google'], publicUrl: 'https://example.com/fixture.png', browserExe: 'Z:/missing-browser.exe' });
  assert.equal(result.failures.length, 3);
  assert(result.failures.every(f => /找不到 Edge/.test(f.reason)));
});

test('public hosting requires explicit opt-in and uses fixed nonredirecting endpoint', async () => {
  calls.length = 0;
  await core.reverseSearch(png, 'image/png', { engines: ['bing'], browserExe: 'Z:/missing.exe' });
  assert.equal(calls.length, 0);
  await core.reverseSearch(png, 'image/png', { engines: ['bing'], browserExe: 'Z:/missing.exe', allowPublicUpload: true });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, 'https://litterbox.catbox.moe/resources/internals/api.php');
  assert.equal(calls[0].options.redirect, 'error');
});

test('concurrent callers serialize and queue recovers after failure', async () => {
  const previous = globalThis.fetch;
  let active = 0, max = 0;
  globalThis.fetch = async (...args) => {
    active++; max = Math.max(max, active);
    try { await new Promise(r => setTimeout(r, 10)); return await previous(...args); }
    finally { active--; }
  };
  try {
    await Promise.all(Array.from({ length: 3 }, () => core.reverseSearch(png, 'image/png', { engines: ['saucenao'] })));
    assert.equal(max, 1);
    await assert.rejects(core.reverseSearch(png, 'image/png', { engines: ['bing'], publicUrl: 'http://127.0.0.1/a' }));
    const result = await core.reverseSearch(png, 'image/png', { engines: ['saucenao'] });
    assert.deepEqual(result.enginesUsed, ['saucenao']);
  } finally { globalThis.fetch = previous; }
});

// The test deadline includes starting Node on Windows. The CLI still times out its proxy check after 3 s.
const childTimeoutMs = 30_000;

test('environment check fails for missing browser and bad proxy; CLI errors exit nonzero', () => {
  const cli = fileURLToPath(new URL('./runtime/bin/fish.mjs', import.meta.url));
  for (const args of [['--check', '--browser', 'Z:/missing.exe'], ['--check', '--engines', 'saucenao', '--proxy', 'http://127.0.0.1:1']]) {
    const result = spawnSync(process.execPath, [cli, ...args], { encoding: 'utf8', windowsHide: true, timeout: childTimeoutMs });
    assert.ifError(result.error);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /查询失败/);
  }
});

test('worker rejects arbitrary local paths without uploading', () => {
  const worker = fileURLToPath(new URL('./runtime/worker.mjs', import.meta.url));
  const result = spawnSync(process.execPath, [worker], { input: JSON.stringify({ source: fileURLToPath(new URL('./runtime/LICENSE', import.meta.url)), config: cfg }), encoding: 'utf8', windowsHide: true, timeout: childTimeoutMs });
  assert.ifError(result.error);
  assert.equal(result.status, 1);
  assert.match(JSON.parse(result.stdout).error, /不能指定本机文件/);
});

test('safe download refuses a redirect into loopback and pins the resolved IP', async () => {
  const original = http.request;
  let requests = 0;
  http.request = (opts, callback) => {
    requests++;
    assert.equal(opts.hostname, '203.0.113.10');
    const req = new EventEmitter();
    req.destroy = () => {};
    req.end = () => {
      const response = Readable.from([]);
      response.statusCode = 302;
      response.headers = { location: 'http://127.0.0.1/private' };
      callback(response);
    };
    return req;
  };
  try {
    await assert.rejects(readImage('http://example.com/picture'), /禁止访问/);
    assert.equal(requests, 1);
  } finally { http.request = original; }
});

test('browser launch and CDP failure clean up child processes', async () => {
  const original = { spawn: childProcess.spawn, execFileSync: childProcess.execFileSync, fetch: globalThis.fetch, ws: globalThis.WebSocket };
  let starts = 0, kills = 0;
  const profile = fs.mkdtempSync(path.join(os.tmpdir(), 'fish-lifecycle-test-'));
  // This test uses a private module instance so its profile cannot touch daily cookies.
  const previousState = process.env.FISH_STATE_DIR;
  process.env.FISH_STATE_DIR = profile;
  childProcess.spawn = (_exe, args) => {
    starts++;
    const dir = args.find(x => x.startsWith('--user-data-dir=')).slice('--user-data-dir='.length);
    fs.writeFileSync(path.join(dir, 'DevToolsActivePort'), '12345');
    const proc = new EventEmitter(); proc.pid = 123456; proc.kill = () => { kills++; };
    return proc;
  };
  childProcess.execFileSync = () => Buffer.from('');
  syncBuiltinESMExports();
  globalThis.fetch = async () => new Response(JSON.stringify([{ type: 'page', webSocketDebuggerUrl: 'ws://127.0.0.1:12345/devtools/page/mock' }]));
  globalThis.WebSocket = class extends EventTarget {
    constructor() { super(); setImmediate(() => this.dispatchEvent(new Event('error'))); }
    close() {}
  };
  try {
    const isolated = await import('./runtime/src/fish-find-chicken.js?lifecycle-test');
    await assert.rejects(isolated.browserProbe('https://www.google.com/', '1', { exe: process.execPath, timeoutMs: 100 }), /CDP/);
    assert.equal(starts, 2);
    assert.equal(kills, 2);
    assert.equal(isolated.browserRunning(), false);
    let protocolClose = false;
    globalThis.WebSocket = class extends EventTarget {
      constructor() { super(); setImmediate(() => this.dispatchEvent(new Event('open'))); }
      send(raw) {
        const request = JSON.parse(raw);
        if (request.method === 'Browser.close') protocolClose = true;
        queueMicrotask(() => {
          this.dispatchEvent(new MessageEvent('message', { data: JSON.stringify({ id: request.id, result: request.method === 'Runtime.evaluate' ? { result: { value: 1 } } : {} }) }));
          if (request.method === 'Page.navigate') this.dispatchEvent(new MessageEvent('message', { data: JSON.stringify({ method: 'Page.loadEventFired' }) }));
        });
      }
      close() {}
    };
    assert.equal(await isolated.browserProbe('https://www.google.com/', '1', { exe: process.execPath, timeoutMs: 100, settleMs: 0 }), 1);
    await isolated.closeBrowser();
    assert.equal(protocolClose, true);
    assert.equal(kills, 3);
    assert.equal(isolated.browserRunning(), false);
  } finally {
    childProcess.spawn = original.spawn; childProcess.execFileSync = original.execFileSync; syncBuiltinESMExports();
    globalThis.fetch = original.fetch; globalThis.WebSocket = original.ws;
    if (previousState === undefined) delete process.env.FISH_STATE_DIR; else process.env.FISH_STATE_DIR = previousState;
    assert(path.resolve(profile).startsWith(path.resolve(os.tmpdir()) + path.sep));
    fs.rmSync(profile, { recursive: true, force: true });
  }
});
