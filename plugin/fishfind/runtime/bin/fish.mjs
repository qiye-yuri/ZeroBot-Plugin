#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';
import net from 'node:net';
import { fileURLToPath } from 'node:url';
import { closeBrowser, resolveBrowserExe, engineLabels } from '../src/fish-find-chicken.js';
import { readImage } from '../src/input.js';
import { validateConfig, queryImage } from '../src/query.js';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const usage = `鱼鱼找鸡（修订版）
用法：node bin/fish.mjs <图片文件或网址> [--json]
  --engines lens,saucenao,tracemoe  引擎列表
  --max 3                         最多返回账号数
  --timeout 45                    每阶段等待秒数（非总耗时）
  --proxy http://127.0.0.1:7897    浏览器专用代理
  --browser <路径>                Edge/Chrome程序路径
  --config <文件>                 默认插件目录config.json
  --no-strict                     关闭名字一致性过滤
  --check                         检查Node、浏览器及代理端口
  --help                          显示帮助
图片会发送到所选搜图服务。Bing/Yandex/google需要公网图片地址；
本机图片需在配置中启用allowPublicUpload，才会上传到临时图床。`;

export function parseArgs(args) {
  const out = { config: '', image: '', json: false, check: false, overrides: {} };
  const fields = { '--engines': 'engines', '--max': 'maxAccounts', '--timeout': 'timeoutMs', '--proxy': 'proxy', '--browser': 'browserExe' };
  for (let i = 0; i < args.length; i++) {
    const a = args[i];
    if (a === '--help' || a === '-h') out.help = true;
    else if (a === '--json') out.json = true;
    else if (a === '--check') out.check = true;
    else if (a === '--no-strict') out.overrides.strictConsensus = false;
    else if (fields[a] || a === '--config') {
      const v = args[++i];
      if (v === undefined || v.startsWith('--')) throw new Error(`${a}缺少参数`);
      if (a === '--config') out.config = v;
      else out.overrides[fields[a]] = a === '--engines' ? v.split(',').map(x => x.trim())
        : a === '--max' ? Number(v) : a === '--timeout' ? Number(v) * 1000 : v;
    } else if (a.startsWith('-')) throw new Error(`未知参数：${a}`);
    else if (out.image) throw new Error('一次只能查询一张图片');
    else out.image = a;
  }
  return out;
}

export async function checkEnvironment(cfg) {
  if (Number(process.versions.node.split('.')[0]) < 22 || typeof WebSocket !== 'function') throw new Error('请使用Node.js 22或以上版本');
  if (cfg.engines.some(id => !['saucenao', 'iqdb', 'tracemoe'].includes(id)) && !resolveBrowserExe(cfg.browserExe)) throw new Error('找不到所配置的Edge/Chrome程序');
  if (cfg.proxy) {
    const u = new URL(cfg.proxy);
    await new Promise((resolve, reject) => {
      const socket = net.connect({ host: u.hostname.replace(/^\[|\]$/g, ''), port: Number(u.port || (u.protocol === 'https:' ? 443 : u.protocol === 'socks5:' ? 1080 : 80)) });
      socket.setTimeout(3000);
      socket.once('connect', () => { socket.destroy(); resolve(); });
      socket.once('timeout', () => { socket.destroy(); reject(new Error('代理端口连接超时')); });
      socket.once('error', () => reject(new Error('代理端口不可连接')));
    });
  }
  return '本机环境检查通过；未上传图片，不代表外部引擎可达或已通过验证码。';
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  if (args.help) { console.log(usage); return 0; }
  const configFile = args.config ? path.resolve(args.config) : path.join(root, 'config.json');
  const saved = fs.existsSync(configFile) ? JSON.parse(fs.readFileSync(configFile, 'utf8').replace(/^\uFEFF/, '')) : {};
  const cfg = validateConfig({ ...saved, ...args.overrides });
  if (args.check) { console.log(await checkEnvironment(cfg)); console.log(engineLabels(cfg.engines).join(' / ')); return 0; }
  if (!args.image) { console.log(usage); return 2; }
  if (!cfg.enabled) throw new Error('鱼鱼找鸡已关闭');
  const image = await readImage(args.image, { allowLocal: true });
  const start = Date.now();
  const result = await queryImage(image, cfg, args.json ? null : text => console.error(text));
  const output = { ...result, source: image.source, elapsedMs: Date.now() - start };
  console.log(args.json ? JSON.stringify(output, null, 2) : result.text);
  return result.enginesUsed.length ? 0 : 1;
}

if (process.argv[1] && fs.realpathSync(process.argv[1]) === fs.realpathSync(fileURLToPath(import.meta.url))) {
  let code = 1;
  try { code = await main(); }
  catch (error) { console.error(`查询失败：${error.message}`); }
  finally { await closeBrowser(); }
  process.exitCode = code;
}
