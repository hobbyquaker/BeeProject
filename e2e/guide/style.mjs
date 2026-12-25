// How the guide's pictures look: a coloured ground, a tight crop of the real app, and on it what
// makes somebody stop scrolling: big captions in boxes, arrows, rings, numbers, a text marker.
// Everything is placed in stage pixels; what an arrow points at comes from the live page
// (`shoot(…, marks)`), so the drawing follows the interface when that changes.
import { readFileSync } from 'node:fs';

const root = new URL('../../', import.meta.url);
const file = (path) => readFileSync(new URL(path, root));
const font = file('web/node_modules/@fontsource-variable/figtree/files/figtree-latin-wght-normal.woff2').toString('base64');
const bee = file('web/static/brand/logo.svg').toString('base64');

const INK = '#2b1b12';
const GROUNDS = {
	honey: ['#ffc933', '#ff9f1c'],
	grape: ['#8f6bff', '#5a35e8'],
	coral: ['#ff7a6b', '#f0386b'],
	mint: ['#2fd8a8', '#0a9f8f'],
	sky: ['#45b8ff', '#2f6bf2']
};

/** Honeycomb, barely there. */
const comb = encodeURIComponent(
	'<svg xmlns="http://www.w3.org/2000/svg" width="112" height="194"><path d="M56 2 L110 33 V96 L56 127 L2 96 V33 Z M56 127 V192 M2 96 L-52 127 M110 96 L164 127" fill="none" stroke="#fff" stroke-opacity=".17" stroke-width="5"/></svg>'
);

const css = `
@font-face { font-family: Fig; src: url(data:font/woff2;base64,${font}) format('woff2'); font-weight: 300 900; }
* { box-sizing: border-box; margin: 0; }
body { font-family: Fig; color: ${INK}; overflow: hidden; position: relative; -webkit-font-smoothing: antialiased; }
body > * { position: absolute; }
svg.draw { inset: 0; overflow: visible; }
.shot { overflow: hidden; background: #fcfbf8; }
.shot img { position: absolute; left: 0; top: 0; }
.card { border-radius: 34px; box-shadow: 0 0 0 8px #fff, 0 26px 60px rgb(30 10 0 / .38); }
.cap { display: flex; flex-direction: column; width: max-content; font-weight: 850; line-height: 1.02; letter-spacing: -.02em; }
.cap span { display: block; width: max-content; padding: .13em .32em .2em; border-radius: .24em; }
.cap span + span { margin-top: -.02em; }
.white span { background: #fff; color: ${INK}; }
.ink span { background: ${INK}; color: #ffd23f; }
.red span { background: #ff2e4d; color: #fff; }
.honey span { background: #ffd23f; color: ${INK}; }
.shout { filter: drop-shadow(0 .07em 0 rgb(43 27 18 / .55)); }
.shout span { color: #fff; font-weight: 900; padding: 0 .1em; -webkit-text-stroke: .2em ${INK}; paint-order: stroke fill; }
.shout b { color: #ffd23f; font-weight: 900; }
.boxed { filter: drop-shadow(0 10px 18px rgb(30 10 0 / .28)); }
.num { width: 92px; height: 92px; border-radius: 50%; background: ${INK}; color: #ffd23f; font-weight: 900; font-size: 58px; display: grid; place-items: center; box-shadow: 0 0 0 7px #fff, 0 12px 24px rgb(30 10 0 / .35); }
`;

/** Takes a detail of the page: `area` is a clip or a locator; `marks` are places to point at later. */
export async function shoot(page, area, marks = {}, pad = 0) {
	const box = 'width' in area ? area : await area.boundingBox();
	const [px, py] = Array.isArray(pad) ? pad : [pad, pad];
	const clip = { x: Math.max(0, box.x - px), y: Math.max(0, box.y - py), width: box.width + 2 * px, height: box.height + 2 * py };
	const at = {};
	for (const [name, locator] of Object.entries(marks)) {
		const b = await locator.boundingBox();
		if (!b) throw new Error(`nothing to point at for "${name}"`);
		at[name] = { x: b.x - clip.x, y: b.y - clip.y, w: b.width, h: b.height };
	}
	const png = await page.screenshot({ clip, animations: 'disabled' });
	return { src: `data:image/png;base64,${png.toString('base64')}`, w: clip.width, h: clip.height, at };
}

/** Puts a shot on the stage. `.at(name)` is where a mark ended up. */
export function place(shot, { x, y, width, height, rotate = 0, kind = 'card' }) {
	const scale = width / shot.w;
	const h = height ?? shot.h * scale;
	const html = `<div class="shot ${kind}" style="left:${x}px;top:${y}px;width:${width}px;height:${h}px;transform:rotate(${rotate}deg)"><img src="${shot.src}" style="width:${width}px"></div>`;
	const at = (name) => {
		const m = shot.at[name];
		if (!m) throw new Error(`no mark "${name}"`);
		// Around the centre of the card, as the rotation goes.
		const [cx, cy] = [width / 2, h / 2];
		const a = (rotate * Math.PI) / 180;
		const dx = (m.x + m.w / 2) * scale - cx;
		const dy = (m.y + m.h / 2) * scale - cy;
		const mx = x + cx + dx * Math.cos(a) - dy * Math.sin(a);
		const my = y + cy + dx * Math.sin(a) + dy * Math.cos(a);
		return { x: mx - (m.w * scale) / 2, y: my - (m.h * scale) / 2, w: m.w * scale, h: m.h * scale, cx: mx, cy: my };
	};
	return { html, at, shot, scale, bottom: y + h };
}

/**
 * Words on the picture, one entry per line. Kinds: white, ink, red and honey are boxes, shout is
 * the outlined thumbnail lettering (`*word*` turns yellow). `x`, `y`: the middle of the block.
 */
export function caption(lines, { x, y, size = 72, kind = 'white', rotate = 0, align = 'center' }) {
	const items = [lines].flat().map((l) => `<span>${l.replace(/\*(.+?)\*/g, '<b>$1</b>')}</span>`);
	const flex = { center: 'center', left: 'flex-start', right: 'flex-end' }[align];
	const shift = { center: '-50%', left: '0', right: '-100%' }[align];
	return `<div class="cap ${kind} ${kind === 'shout' ? '' : 'boxed'}" style="left:${x}px;top:${y}px;font-size:${size}px;align-items:${flex};transform:translate(${shift},-50%) rotate(${rotate}deg)">${items.join('')}</div>`;
}

const draw = (body) => `<svg class="draw" width="100%" height="100%">${body}</svg>`;

/** A curved arrow. `bend` pushes the middle sideways, in parts of the length. */
export function arrow(from, to, { bend = 0.25, color = '#ff2e4d', width = 15 } = {}) {
	const [dx, dy] = [to.x - from.x, to.y - from.y];
	const mid = { x: (from.x + to.x) / 2 - dy * bend, y: (from.y + to.y) / 2 + dx * bend };
	const a = Math.atan2(to.y - mid.y, to.x - mid.x);
	const wing = (turn) => `${to.x - 58 * Math.cos(a + turn)} ${to.y - 58 * Math.sin(a + turn)}`;
	const path = `M${from.x} ${from.y} Q${mid.x} ${mid.y} ${to.x} ${to.y} M${wing(0.55)} L${to.x} ${to.y} L${wing(-0.55)}`;
	const line = (stroke, w) => `<path d="${path}" fill="none" stroke="${stroke}" stroke-width="${w}" stroke-linecap="round" stroke-linejoin="round"/>`;
	return draw(line('#fff', width + 14) + line(color, width));
}

/** A ring as if drawn with a marker, around a mark. */
export function ring(r, { pad = 18, color = '#ff2e4d', width = 11 } = {}) {
	const [rx, ry] = [(r.w / 2) * 1.1 + pad, (r.h / 2) * 1.18 + pad];
	const p = [];
	for (let i = 0; i <= 44; i++) {
		// A bit more than once around, and not quite where it began.
		const a = -2.2 + (i / 40) * Math.PI * 2;
		const f = 1 + i * 0.0022;
		p.push(`${(r.cx + rx * f * Math.cos(a)).toFixed(1)} ${(r.cy + ry * f * Math.sin(a)).toFixed(1)}`);
	}
	const line = (stroke, w) => `<polyline points="${p.join(',')}" fill="none" stroke="${stroke}" stroke-width="${w}" stroke-linecap="round" stroke-linejoin="round"/>`;
	return draw(line('#fff', width + 10) + line(color, width));
}

/** A numbered step; `x`, `y` is its middle. */
export const step = (n, x, y) => `<div class="num" style="left:${x - 46}px;top:${y - 46}px">${n}</div>`;

/** A text marker over some words. */
export const marker = (r) =>
	`<div style="left:${r.x - 10}px;top:${r.y - 4}px;width:${r.w + 20}px;height:${r.h + 8}px;border-radius:14px;background:#ffe600;mix-blend-mode:multiply;opacity:.75;transform:rotate(-.8deg)"></div>`;

/** The bee as a sticker. */
export const sticker = (x, y, size, rotate = 0, flip = false) =>
	`<img src="data:image/svg+xml;base64,${bee}" style="left:${x - size / 2}px;top:${y - size / 2}px;width:${size}px;transform:rotate(${rotate}deg) scaleX(${flip ? -1 : 1});filter:drop-shadow(0 12px 16px rgb(30 10 0 / .35))">`;

/** The finished picture as WebP. */
export async function render(browser, { w, h, ground = 'honey' }, layers, quality = 0.8) {
	const page = await browser.newPage({ viewport: { width: w, height: h } });
	const [a, b] = GROUNDS[ground];
	await page.setContent(
		`<style>${css} body { width:${w}px; height:${h}px; background: url("data:image/svg+xml,${comb}"), linear-gradient(150deg, ${a}, ${b}); }</style><body>${layers.flat().join('')}`
	);
	await page.evaluate(async () => {
		await document.fonts.load('800 20px Fig');
		await Promise.all([...document.images].map((i) => i.decode()));
	});
	const png = (await page.screenshot()).toString('base64');
	const webp = await page.evaluate(
		async ([src, q]) => {
			const image = new Image();
			image.src = 'data:image/png;base64,' + src;
			await image.decode();
			const canvas = new OffscreenCanvas(image.width, image.height);
			canvas.getContext('2d').drawImage(image, 0, 0);
			const bytes = new Uint8Array(await (await canvas.convertToBlob({ type: 'image/webp', quality: q })).arrayBuffer());
			let s = '';
			for (const x of bytes) s += String.fromCharCode(x);
			return btoa(s);
		},
		[png, quality]
	);
	await page.close();
	return Buffer.from(webp, 'base64');
}
