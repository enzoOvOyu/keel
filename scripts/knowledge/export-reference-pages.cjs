#!/usr/bin/env node
// Offline reviewer utility. Browser DOM parsing keeps article headings/tables;
// it does not execute vendor scripts, navigate links, or approve sources.
const { chromium } = require('../../node_modules/@playwright/test');
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
(async () => {
  const input = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
  const browser = await chromium.launch({ headless: true });
  try {
    const page = await browser.newPage({ javaScriptEnabled: false });
    await page.route('**/*', route => route.abort());
    const output = [];
    for (const source of input) {
      const original = fs.readFileSync(source.original_path, 'utf8');
      const article = await page.evaluate(raw => {
        const doc = new DOMParser().parseFromString(raw, 'text/html');
        let root;
        for (const selector of ['article.bd-article', 'main article', 'article', '[role="main"]', 'main']) {
          root = doc.querySelector(selector); if (root) break;
        }
        if (!root) throw new Error('No article/main region; explicit source review required');
        root.querySelectorAll('nav,aside,header,footer,script,style,button,form,.headerlink,.prev-next-area,.bd-header-article,.bd-footer-article,.sidebar').forEach(el => el.remove());
        const text = el => el.textContent.replace(/\s+/g, ' ').trim();
        const blocks = [];
        for (const el of root.querySelectorAll('h1,h2,h3,h4,h5,h6,p,li,table,pre,figcaption')) {
          if (el.parentElement.closest('table,pre,li,p')) continue;
          const value = text(el); if (!value) continue;
          if (/^H[1-6]$/.test(el.tagName)) blocks.push('#'.repeat(Number(el.tagName[1])) + ' ' + value);
          else if (el.tagName === 'TABLE') {
            blocks.push(Array.from(el.querySelectorAll('tr')).filter(row => row.closest('table') === el).map(row => '| ' + Array.from(row.children).filter(cell => /^(TH|TD)$/.test(cell.tagName)).map(cell => text(cell) + (cell.colSpan > 1 ? ` [colspan=${cell.colSpan}]` : '') + (cell.rowSpan > 1 ? ` [rowspan=${cell.rowSpan}]` : '')).join(' | ') + ' |').join('\n'));
          } else if (el.tagName === 'PRE') blocks.push('```\n' + el.textContent.trim() + '\n```');
          else blocks.push((el.tagName === 'LI' ? '- ' : '') + value);
        }
        return blocks.join('\n\n');
      }, original);
      if (article.length < 500) throw new Error('Article export unexpectedly short: ' + source.url);
      const bytes = Buffer.from(`# ${source.title}\n\nOfficial source: ${source.url}\n\n${article}\n`);
      const sha256 = crypto.createHash('sha256').update(bytes).digest('hex');
      const destination = path.join('var/knowledge-sources/nvidia', `${source.key}-article-v2-${sha256.slice(0,12)}.md`);
      fs.writeFileSync(destination, bytes);
      output.push({ ...source, local_path: destination, checksum: sha256, size_bytes: bytes.length, export_version: 'article-tables-v2' });
    }
    fs.writeFileSync(process.argv[3], JSON.stringify(output, null, 2) + '\n');
    console.log(`Exported ${output.length} official article pages without navigation/script execution`);
  } finally { await browser.close(); }
})().catch(error => { console.error(error.message); process.exit(1); });
