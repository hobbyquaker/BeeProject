// Builds every generated branding file in web/static from the sources in branding/src.
// Run: cd branding && npm install && npx playwright install --only-shell chromium && npm run build
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { chromium } from 'playwright';
import opentype from 'opentype.js';

const here = new URL('.', import.meta.url);
const out = new URL('../web/static/', here);
mkdirSync(new URL('brand/', out), { recursive: true });

const INK = '#2B1B12', HONEY = '#FFB61E', DEEP = '#D97800', CREAM = '#FFF7E3', TILE = '#FFCB4A', SOFT = '#FFE9B0';

const SLOGAN = 'Less buzz. More done.', TAGLINE = ['Plan your home projects,', 'hobbies and celebrations'];

const clean = (svg) => svg.replace(/<!--[\s\S]*?-->/g, '').replace(/\n\s*/g, '\n').replace(/\n+/g, '\n');
const read = (name) => clean(readFileSync(new URL('src/' + name, here), 'utf8'));
const write = (name, data) => { writeFileSync(new URL(name, out), data); console.log('web/static/' + name); };

const mark = read('mark.svg');
const favicon = read('favicon.svg');
const markInner = mark.replace(/^[\s\S]*?<svg[^>]*>/, '').replace(/<\/svg>\s*$/, '');
const placeMark = (x, y, size) => `<g transform="translate(${x} ${y}) scale(${size / 512})">${markInner}</g>`;

// text becomes outlines, so no file depends on an installed font
const loadFont = (weight) => {
  const b = readFileSync(new URL(`node_modules/@fontsource/baloo-2/files/baloo-2-latin-${weight}-normal.woff`, here));
  return opentype.parse(b.buffer.slice(b.byteOffset, b.byteOffset + b.byteLength));
};
const bold = loadFont(800), medium = loadFont(600);
const text = (font, str, x, y, size, fill) =>
  ({ svg: `<path fill="${fill}" d="${font.getPath(str, x, y, size).toPathData(2)}"/>`, end: x + font.getAdvanceWidth(str, size) });
const name = (x, y, size, bee, project) => {
  const a = text(bold, 'Bee', x, y, size, bee), b = text(bold, 'Project', a.end, y, size, project);
  return { svg: a.svg + b.svg, end: b.end };
};

const wordmark = (bee, project) => {
  const t = name(168, 116, 112, bee, project);
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${Math.ceil(t.end + 6)} 160" role="img" aria-label="BeeProject">${placeMark(0, 0, 160)}${t.svg}</svg>\n`;
};

// pointy-top honeycomb; pick(col,row) returns the fill of a cell or nothing
const hexPath = (cx, cy, r) => 'M' + [...Array(6)].map((_, i) => {
  const a = Math.PI / 3 * i + Math.PI / 6;
  return `${(cx + r * Math.cos(a)).toFixed(1)} ${(cy + r * Math.sin(a)).toFixed(1)}`;
}).join('L') + 'Z';
const comb = (w, h, r, stroke, width, pick = () => null) => {
  const dx = r * Math.sqrt(3), dy = r * 1.5;
  let s = '';
  for (let row = 0; row * dy < h + r; row++) for (let col = 0; col * dx < w + dx; col++) {
    const cx = col * dx + (row % 2 ? dx / 2 : 0), cy = row * dy;
    const f = pick(col, row);
    s += `<path d="${hexPath(cx, cy, r)}" fill="${f?.fill ?? 'none'}" stroke="${stroke}" stroke-width="${width}" stroke-linejoin="round"/>`;
    if (f?.check) s += `<path d="M${cx - r * .32} ${cy + r * .02}l${r * .22} ${r * .24}l${r * .42} ${-r * .5}" fill="none" stroke="${f.check}" stroke-width="${r * .15}" stroke-linecap="round" stroke-linejoin="round"/>`;
  }
  return s;
};

const tile = (scale, radius) => {
  const m = 512 * scale, o = (512 - m) / 2;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512"><defs><clipPath id="tile"><rect width="512" height="512" rx="${radius}"/></clipPath></defs><g clip-path="url(#tile)"><rect width="512" height="512" fill="${TILE}"/>${comb(512, 512, 74, '#FFD978', 9)}</g>${placeMark(o, o, m)}</svg>`;
};

const og = () => {
  const W = 1200, H = 630;
  const cells = { '0,0': 1, '1,0': 3, '0,1': 2, '3,0': 1, '5,0': 3, '0,5': 1, '1,6': 1, '0,6': 3, '2,6': 2, '4,6': 1, '10,0': 1, '9,0': 3, '9,1': 1, '10,5': 3, '9,5': 1, '9,6': 1, '10,2': 3, '10,6': 1, '6,6': 2 };
  const pick = (c, r) => {
    const v = cells[`${c},${r}`];
    return v === 1 ? { fill: SOFT } : v === 2 ? { fill: HONEY, check: CREAM } : v === 3 ? { fill: HONEY } : null;
  };
  const t = name(72, 284, 122, DEEP, INK);
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${W} ${H}"><rect width="${W}" height="${H}" fill="${CREAM}"/>${comb(W, H, 66, '#FBE6B4', 5, pick)}${placeMark(640, 42, 540)}${t.svg}${text(bold, SLOGAN, 77, 376, 50, INK).svg}${TAGLINE.map((line, i) => text(medium, line, 78, 432 + i * 40, 34, '#6B5647').svg).join('')}</svg>`;
};

const browser = await chromium.launch();
const page = await browser.newPage();
const png = async (svg, w, h = w) => {
  await page.setViewportSize({ width: w, height: h });
  await page.setContent(`<body style="margin:0"><img style="display:block" width="${w}" height="${h}" src="data:image/svg+xml;base64,${Buffer.from(svg).toString('base64')}">`);
  await page.evaluate(() => document.images[0].decode());
  return page.screenshot({ omitBackground: true });
};
// .ico container with PNG entries
const ico = (images) => {
  const head = Buffer.alloc(6 + 16 * images.length);
  head.writeUInt16LE(1, 2); head.writeUInt16LE(images.length, 4);
  let offset = head.length;
  images.forEach(({ size, data }, i) => {
    const p = 6 + 16 * i;
    head[p] = head[p + 1] = size;
    head.writeUInt16LE(1, p + 4); head.writeUInt16LE(32, p + 6);
    head.writeUInt32LE(data.length, p + 8); head.writeUInt32LE(offset, p + 12);
    offset += data.length;
  });
  return Buffer.concat([head, ...images.map((i) => i.data)]);
};

write('brand/logo.svg', mark);
write('brand/logo-wordmark.svg', wordmark(DEEP, INK));
write('brand/logo-wordmark-dark.svg', wordmark(HONEY, CREAM));
write('favicon.svg', favicon);
const sizes = [];
for (const size of [16, 32, 48]) sizes.push({ size, data: await png(favicon, size) });
write('favicon.ico', ico(sizes));
write('apple-touch-icon.png', await png(tile(.86, 0), 180));
write('icon-192.png', await png(tile(.88, 112), 192));
write('icon-512.png', await png(tile(.88, 112), 512));
write('icon-maskable-512.png', await png(tile(.7, 0), 512));
write('og-image.png', await png(og(), 1200, 630));
write('manifest.webmanifest', JSON.stringify({
  name: 'BeeProject', short_name: 'BeeProject', description: `${SLOGAN} ${TAGLINE.join(' ')}.`, start_url: '/', scope: '/', display: 'standalone',
  theme_color: HONEY, background_color: CREAM,
  icons: [
    { src: '/icon-192.png', sizes: '192x192', type: 'image/png' },
    { src: '/icon-512.png', sizes: '512x512', type: 'image/png' },
    { src: '/icon-maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
  ],
}, null, 2) + '\n');

// overview renders of preview.html, not committed
for (const scheme of ['light', 'dark']) {
  await page.emulateMedia({ colorScheme: scheme });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(new URL('preview.html', here).href);
  mkdirSync(new URL('out/', here), { recursive: true });
  await page.screenshot({ path: new URL(`out/preview-${scheme}.png`, here).pathname, fullPage: true });
}
await browser.close();
