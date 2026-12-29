import { reverseSearch, extractAccounts, dropWeakArtwork, formatReply, ENGINE_IDS } from './fish-find-chicken.js';

export const DEFAULTS = {
  enabled: true, engines: ['lens', 'saucenao', 'tracemoe'], timeoutMs: 45000,
  maxAccounts: 3, strictConsensus: true, proxy: '', browserExe: '',
  foundImage: '', sendOnMiss: true, cooldownSec: 30, allowPublicUpload: false
};

export function validateConfig(config = {}) {
  const cfg = { ...DEFAULTS, ...config };
  if (!Array.isArray(cfg.engines) || !cfg.engines.length || cfg.engines.some(x => !ENGINE_IDS.includes(x))) throw new Error('engines必须是非空的已知引擎列表');
  cfg.engines = [...new Set(cfg.engines)];
  for (const [key, min, max] of [['timeoutMs', 1000, 120000], ['maxAccounts', 1, 10], ['cooldownSec', 0, 3600]]) {
    if (!Number.isFinite(cfg[key]) || cfg[key] < min || cfg[key] > max || !Number.isInteger(cfg[key])) throw new Error(`${key}必须为${min}–${max}之间的整数`);
  }
  for (const key of ['enabled', 'strictConsensus', 'sendOnMiss', 'allowPublicUpload']) {
    if (typeof cfg[key] !== 'boolean') throw new Error(`${key}必须为布尔值`);
  }
  for (const key of ['proxy', 'browserExe', 'foundImage']) if (typeof cfg[key] !== 'string') throw new Error(`${key}必须为字符串`);
  if (cfg.proxy) {
    const u = new URL(cfg.proxy);
    if (!['http:', 'https:', 'socks5:'].includes(u.protocol) || u.username || u.password) throw new Error('浏览器代理须为不含账号密码的http/https/socks5地址');
  }
  return cfg;
}

export async function queryImage(image, config = {}, onLog = null) {
  const cfg = validateConfig(config);
  if (!cfg.enabled) throw new Error('鱼鱼找鸡已关闭');
  const result = await reverseSearch(image.bytes, image.mimeType, {
    engines: cfg.engines, timeoutMs: cfg.timeoutMs, proxy: cfg.proxy,
    browserExe: cfg.browserExe, publicUrl: image.publicUrl,
    allowPublicUpload: cfg.allowPublicUpload, onLog
  });
  const dropped = [];
  const raw = extractAccounts(result.candidates, { max: 100, strictNames: cfg.strictConsensus, onDrop: item => dropped.push(item) });
  const filtered = dropWeakArtwork(raw);
  const accounts = filtered.accounts.slice(0, cfg.maxAccounts);
  const text = formatReply({ ...result, accounts, artworkDropped: filtered.dropped,
    nameDropped: dropped.length, consensusName: dropped[0]?.consensus?.name || '',
    droppedHandles: dropped.map(x => x.account.handle) });
  return { ...result, accounts, text };
}
