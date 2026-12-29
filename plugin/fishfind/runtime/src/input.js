import fs from 'node:fs';
import { safeFetchBuffer, looksLikeImageBuffer } from './safe-fetch.js';

export const MAX_IMAGE_BYTES = 20 * 1024 * 1024;

export function checkedImage(bytes, source = '') {
  if (!Buffer.isBuffer(bytes)) bytes = Buffer.from(bytes);
  if (!bytes.length || bytes.length > MAX_IMAGE_BYTES) throw new Error('图片为空或超过20MiB');
  if (!looksLikeImageBuffer(bytes)) throw new Error('只接受PNG/JPEG/GIF/WebP图片，不能上传其他文件');
  const mimeType = bytes[0] === 0x89 ? 'image/png' : bytes[0] === 0xff ? 'image/jpeg'
    : bytes[0] === 0x47 ? 'image/gif' : 'image/webp';
  return { bytes, mimeType, source };
}

export async function readImage(source, { allowLocal = false } = {}) {
  source = String(source ?? '');
  if (/^https?:\/\//i.test(source)) {
    const got = await safeFetchBuffer(source, MAX_IMAGE_BYTES);
    return { ...checkedImage(got.buffer, source), publicUrl: got.url };
  }
  if (source.startsWith('base64://')) {
    const encoded = source.slice(9);
    // Repeating a group per quartet exhausts V8's regexp stack on larger QQ images.
    if (encoded.length > Math.ceil(MAX_IMAGE_BYTES / 3) * 4 || encoded.length % 4 !== 0 || !/^[A-Za-z0-9+/]+={0,2}$/.test(encoded)) {
      throw new Error('图片Base64无效或超过20MiB');
    }
    return checkedImage(Buffer.from(encoded, 'base64'));
  }
  if (!allowLocal) throw new Error('聊天指令不能指定本机文件，请直接发送或引用图片');
  const fd = fs.openSync(source, 'r');
  try {
    const stat = fs.fstatSync(fd);
    if (!stat.isFile() || stat.size > MAX_IMAGE_BYTES) throw new Error('图片不是普通文件或超过20MiB');
    // Bounded even if the file grows after fstat.
    const bytes = Buffer.alloc(Math.min(stat.size + 1, MAX_IMAGE_BYTES + 1));
    let count = 0;
    while (count < bytes.length) {
      const n = fs.readSync(fd, bytes, count, bytes.length - count, null);
      if (!n) break;
      count += n;
    }
    return checkedImage(bytes.subarray(0, count), source);
  } finally { fs.closeSync(fd); }
}
