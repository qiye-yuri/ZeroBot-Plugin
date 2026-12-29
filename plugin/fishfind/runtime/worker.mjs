// One bounded request from the Go host. No shell interpolation or local paths from chat.
import { closeBrowser } from './src/fish-find-chicken.js';
import { readImage } from './src/input.js';
import { queryImage } from './src/query.js';
let input = '';
try {
  for await (const chunk of process.stdin) {
    input += chunk;
    if (input.length > 29 * 1024 * 1024) throw new Error('输入超过限制');
  }
  const request = JSON.parse(input);
  const image = await readImage(request.source);
  const result = await queryImage(image, request.config);
  console.log(JSON.stringify({ text: result.text, accounts: result.accounts, enginesUsed: result.enginesUsed, failures: result.failures }));
} catch (error) {
  console.log(JSON.stringify({ error: String(error.message).slice(0, 400) }));
  process.exitCode = 1;
} finally { await closeBrowser(); }
