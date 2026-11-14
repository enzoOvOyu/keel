import fs from 'node:fs';import path from 'node:path';
const output=process.argv[2];const manifest=JSON.parse(fs.readFileSync(path.join(output,'.vite/manifest.json'),'utf8'));
const styles=new Set(),visited=new Set();function visit(key){if(visited.has(key))return;visited.add(key);for(const css of manifest[key]?.css||[])styles.add(css);for(const key2 of manifest[key]?.imports||[])visit(key2)}
const entry=manifest['keel/entry.ts'].file;const host='host-'+path.basename(entry);
visit('keel/entry.ts');fs.writeFileSync(path.join(output,'manifest.json'),JSON.stringify({entry,host,styles:[...styles]}));

fs.writeFileSync(path.join(output,host),`import * as workbench from './${entry}'; window.__keelFlowWorkbench=workbench;\n`);
