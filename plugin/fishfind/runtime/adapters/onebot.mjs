import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { readImage } from '../src/input.js';
import { validateConfig, queryImage } from '../src/query.js';
import { engineLabels } from '../src/fish-find-chicken.js';
export { closeBrowser, engineLabels } from '../src/fish-find-chicken.js';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const lastUse = new Map();
const decode = text => String(text).replace(/&#44;/g, ',').replace(/&#91;/g, '[').replace(/&#93;/g, ']').replace(/&amp;/g, '&');
export function segments(raw) {
  if (Array.isArray(raw)) return raw;
  const out = [];
  let end = 0;
  for (const m of String(raw ?? '').matchAll(/\[CQ:([a-z_]+)((?:,[^\]]*)?)\]/g)) {
    if (m.index > end) out.push({ type: 'text', data: { text: decode(raw.slice(end, m.index)) } });
    const data = {};
    for (const pair of m[2].split(',').slice(1)) {
      const i = pair.indexOf('=');
      if (i > 0) data[pair.slice(0, i)] = decode(pair.slice(i + 1));
    }
    out.push({ type: m[1], data });
    end = m.index + m[0].length;
  }
  if (end < String(raw ?? '').length) out.push({ type: 'text', data: { text: decode(raw.slice(end)) } });
  return out;
}

export function commandText(raw) {
  return segments(raw).filter(s => s.type === 'text').map(s => s.data?.text || '').join('').trim();
}

function receiptFailed(result) {
  return (result?.status != null && result.status !== 'ok') || Number(result?.retcode ?? 0) !== 0;
}

function sameConversation(data, event, id) {
  if (String(data?.message_id) !== String(id)) return false;
  if (data.self_id && String(data.self_id) !== String(event.self_id)) return false;
  if (event.group_id) return data.message_type !== 'private' && String(data.group_id) === String(event.group_id);
  if (data.group_id || data.message_type === 'group') return false;
  const sender = String(data.sender?.user_id || '');
  const user = String(event.user_id || '');
  const bot = String(event.self_id || '');
  const target = String(data.target_id || '');
  const peer = String(data.user_id || '');
  if (!sender || !user) return false;
  if (sender === user) return (!target || target === bot) && (!peer || peer === user);
  if (sender !== bot) return false;
  return target ? target === user && (!peer || peer === user || peer === bot) : peer === user;
}

async function imageFromMessage(event, onebot, index = 1) {
  const list = segments(event?.message ?? event?.raw_message);
  let images = list.filter(s => s.type === 'image');
  let image = images[index - 1];
  if (!image) {
    const reply = list.find(s => s.type === 'reply');
    const id = event?.reply?.id ?? reply?.data?.id;
    if (id) {
      const result = await onebot('get_msg', { message_id: Number(id) });
      if (receiptFailed(result)) throw new Error('引用消息读取失败');
      const data = result?.data ?? result;
      if (!sameConversation(data, event, id)) throw new Error('引用消息不属于当前会话');
      images = images.concat(segments(data.message ?? data.raw_message).filter(s => s.type === 'image'));
      image = images[index - 1];
    }
  }
  if (!image) throw new Error('请引用图片发送 /鱼鱼找鸡，或将指令和图片一起发送');
  let source = image.data?.url || image.data?.file || '';
  if (source && !/^(https?:\/\/|base64:\/\/)/i.test(source)) {
    if (/[\\/:]/.test(source)) throw new Error('聊天消息不能指定本机文件');
    const got = await onebot('get_image', { file: source });
    if (receiptFailed(got)) throw new Error('图片读取失败');
    source = (got?.data ?? got)?.url || '';
  }
  return readImage(source);
}

export async function handleFishCommand({ text, key, event = {}, onebot, config = {}, isOwner = false }) {
  const raw = commandText(text ?? event.message ?? event.raw_message);
  const match = raw.match(/^\/鱼鱼找鸡(?:\s+(.+))?$/);
  if (!match) return { handled: false };
  const expected = event.group_id ? 'group:' + event.group_id : 'private:' + event.user_id;
  if (key !== expected || !/^(group|private):[1-9]\d*$/.test(key)) throw new Error('会话标识与消息不一致');
  const [kind, id] = key.split(':');
  if ((event.message_type && event.message_type !== kind) || !Number.isSafeInteger(Number(id))) throw new Error('会话标识与消息不一致');
  const action = kind === 'group' ? 'send_group_msg' : 'send_private_msg';
  const send = async message => {
    const result = await onebot(action, { [kind === 'group' ? 'group_id' : 'user_id']: Number(id), message });
    if (receiptFailed(result)) throw new Error('OneBot未确认发送成功');
  };
  const say = text => send([{ type: 'text', data: { text } }]);
  try {
    const file = path.join(root, 'config.json');
    const saved = fs.existsSync(file) ? JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, '')) : {};
    const cfg = validateConfig({ ...saved, ...config });
    if (!cfg.enabled) { await say('鱼鱼找鸡已关闭'); return { handled: true }; }
    const who = `${key}|${event.user_id || ''}`;
    const now = Date.now();
    for (const [k, at] of lastUse) if (now - at > 3600000) lastUse.delete(k);
    if (now - (lastUse.get(who) || 0) < cfg.cooldownSec * 1000) { await say('刚查过，请稍后再试'); return { handled: true }; }
    const arg = match[1]?.trim() || '';
    const selection = /^[1-3]$/.test(arg) ? Number(arg) : 0;
    if (arg && !selection && !(isOwner === true && cfg.allowLocalFiles === true)) throw new Error('聊天指令不能指定本机文件，请发送或引用图片');
    lastUse.set(who, now);
    const image = arg && !selection ? await readImage(arg, { allowLocal: true }) : await imageFromMessage(event, onebot, selection || 1);
    await say('收到，开始找鸡；图片将发送到所选搜图服务');
    const result = await queryImage(image, cfg);
    if (!result.accounts.length && !cfg.sendOnMiss && result.enginesUsed.length) return { handled: true };
    if (result.accounts.length && cfg.foundImage) {
      try {
        const found = await readImage(cfg.foundImage, { allowLocal: true });
        await send([{ type: 'image', data: { file: 'base64://' + found.bytes.toString('base64') } }, { type: 'text', data: { text: result.text } }]);
        return { handled: true };
      } catch { /* Preserve text if the configured sticker or image delivery fails. */ }
    }
    await say(result.text);
  } catch (error) { await say(`鱼鱼找鸡失败：${error.message}`); }
  return { handled: true };
}

export default { handleFishCommand, engineLabels };
