// Static server for public/ that also applies the first block of public/_headers,
// so the tests run under the same Content-Security-Policy as production.
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
const root = path.resolve(process.argv[2] ?? '../public');
const port = Number(process.argv[3] ?? 8123);
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.wasm': 'application/wasm' };
const headers = {};
let inAll = false;
for (const line of fs.readFileSync(path.join(root, '_headers'), 'utf8').split('\n')) {
  if (!line.startsWith(' ') && line.trim()) inAll = line.trim() === '/*';
  else if (inAll && line.includes(':')) { const i = line.indexOf(':'); headers[line.slice(0, i).trim()] = line.slice(i + 1).trim(); }
}
http.createServer((req, res) => {
  let p = path.join(root, decodeURIComponent(req.url.split('?')[0]));
  if (!p.startsWith(root)) { res.writeHead(403).end(); return; }
  if (fs.existsSync(p) && fs.statSync(p).isDirectory()) p = path.join(p, 'index.html');
  fs.readFile(p, (err, body) => {
    if (err) { res.writeHead(404).end('not found'); return; }
    res.writeHead(200, { ...headers, 'content-type': types[path.extname(p)] ?? 'application/octet-stream' }).end(body);
  });
}).listen(port, '127.0.0.1');
