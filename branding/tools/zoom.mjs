// contact sheet: each SVG rasterised at 16/32/48 px, then enlarged with hard pixels
import {chromium} from 'playwright';import fs from 'fs';
const [,,out,...f]=process.argv;const b=await chromium.launch();const p=await b.newPage({viewport:{width:1300,height:f.length*2*200}});
const u=f.map(x=>'data:image/svg+xml;base64,'+fs.readFileSync(x).toString('base64'));
await p.setContent('<body style="margin:0"></body>');
await p.evaluate(async u=>{for(const s of u)for(const bg of['#fff','#202124']){const d=document.createElement('div');d.style.cssText='height:200px;display:flex;align-items:center;gap:20px;background:'+bg;document.body.append(d);for(const n of[16,32,48]){const i=new Image(n,n);i.src=s;await i.decode();const c=document.createElement('canvas');c.width=c.height=n;c.getContext('2d').drawImage(i,0,0,n,n);c.style.cssText='width:192px;image-rendering:pixelated';d.append(c,i)}const i=new Image(190,190);i.src=s;await i.decode();d.append(i)}},u);
await p.screenshot({path:out});await b.close();
