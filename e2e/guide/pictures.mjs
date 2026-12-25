// The pictures of the guide, by file name. Each gets the running app and says what is on the stage.
import { arrow, caption, marker, place, ring, shoot, step, sticker } from './style.mjs';
import { faces } from './faces.mjs';

const square = (ground) => ({ w: 1080, h: 1080, ground });
const wide = (ground) => ({ w: 1080, h: 860, ground });
const story = (ground) => ({ w: 720, h: 1280, ground });

const face = (who, x, y, size) =>
	`<div style="left:${x}px;top:${y}px;width:${size}px;height:${size}px;border-radius:50%;overflow:hidden;box-shadow:0 0 0 5px #fff">${faces[who].replace('width="384" height="384"', `width="${size}" height="${size}"`)}</div>`;

/** A bubble of the group chat; without `who` it is one's own. */
const bubble = (who, name, text, y, { big = false } = {}) => {
	const mine = !who;
	const box = `<div style="top:${y}px;${mine ? 'right:56px' : 'left:170px'};background:${mine ? '#ffd23f' : '#fff'};border-radius:36px;border-bottom-${mine ? 'right' : 'left'}-radius:8px;padding:14px 32px 20px;font-size:${big ? 56 : 46}px;font-weight:${big ? 850 : 600};line-height:1.15;width:max-content;box-shadow:0 8px 20px rgb(30 10 0 / .2)">${name ? `<div style="font-size:28px;font-weight:800;color:#7a5cff">${name}</div>` : ''}${text}</div>`;
	return (who ? face(who, 52, y + 24, 92) : '') + box;
};

/** A whole phone screen with a coloured rim, for the upright stories. */
const screen = async (page, marks) => place(await shoot(page, { x: 0, y: 0, width: 390, height: 698 }, marks), { x: 24, y: 48, width: 672, height: 1206 });

/** Which one of the stories this is, as the bars at the top. */
const bars = (n, of) =>
	Array.from({ length: of }, (_, i) => `<div style="left:${44 + (i * 640) / of}px;top:17px;width:${640 / of - 12}px;height:10px;border-radius:5px;background:${i < n ? '#fff' : '#ffffff55'}"></div>`).join('');

/** The decision in the dependencies: a fork with what hangs on each branch. */
async function fork(app) {
	const { t } = app;
	const page = await app.desktop('zoe', 1280, 900);
	await app.go(page, '/p/FILM/graph');
	const at = async (text) => page.getByText(text, { exact: true }).last().boundingBox();
	const boxes = await Promise.all([t.where, t.garage, t.living, t.clear, t.blankets, t.parents].map(at));
	const x = Math.min(...boxes.map((b) => b.x)) - 70;
	const y = Math.min(...boxes.map((b) => b.y)) - 50;
	const right = Math.max(...boxes.map((b) => b.x + b.width)) + 105;
	const bottom = Math.max(...boxes.map((b) => b.y + b.height)) + 45;
	return place(await shoot(page, { x, y, width: right - x, height: bottom - y }), { x: 30, y: 200, width: 1020 });
}

/** Asks the assistant beside the board; what it answers is in data.mjs. */
async function ask(app, question) {
	const { say } = app;
	const page = await app.desktop('mila', 1280, 1100);
	await app.go(page, '/p/FILM/board');
	const toggle = page.getByRole('banner').getByRole('button', { name: say('Assistent', 'Assistant'), exact: true });
	const button = await shoot(page, toggle, {}, 4);
	await toggle.click();
	const input = page.getByLabel(say('Nachricht an den Assistenten', 'Message to the assistant'));
	await input.fill(question);
	await input.press('Enter');
	const panel = page.getByRole('complementary', { name: say('Assistent', 'Assistant') });
	const said = panel.getByText(question, { exact: true }).last();
	await said.waitFor();
	await page.getByRole('button', { name: say('Senden', 'Send'), exact: true }).waitFor();
	await page.waitForTimeout(600);
	return { page, button, panel, said };
}

export const pictures = {
	// ---------------------------------------------------------------- What is it good for?
	async 'start-chat'({ say }) {
		return {
			size: square('grape'),
			layers: [
				caption(say(['POV: Ihr plant eine Filmnacht', 'im Gruppenchat'], ['POV: planning a movie night', 'in the group chat']), { x: 540, y: 128, size: 68 }),
				bubble('emre', 'Emre', say('wer bringt den beamer mit??', 'who’s bringing the projector??'), 262),
				bubble('finn', 'Finn', say('dachte du', 'thought you were'), 420),
				bubble('zoe', 'Zoe', say('welcher tag nochmal', 'what day is it again'), 578),
				bubble(null, '', say('steht oben!!', 'scroll up!!'), 722),
				bubble('emre', 'Emre', say('also. wer bringt den beamer mit', 'so. who’s bringing the projector'), 838),
				caption(say('247 ungelesen', '247 unread'), { x: 845, y: 1010, size: 62, kind: 'red', rotate: -5 })
			]
		};
	},
	async 'start-card'(app) {
		const { say, refs, t } = app;
		const page = await app.phone('mila', 390, 844);
		await app.go(page, '/m/FILM/board');
		const card = page.locator(`[data-card="${refs.projector}"]`);
		const shot = await shoot(page, card, {
			what: card.getByText(t.projector),
			who: card.locator('img').first(),
			when: card.getByText(/^\s*\d+\.? \p{L}+\.?\s*$/u).first()
		}, 3);
		const p = place(shot, { x: 60, y: 360, width: 960, rotate: -2 });
		return {
			size: wide('honey'),
			layers: [
				p.html,
				ring(p.at('when')),
				ring(p.at('who')),
				arrow({ x: 330, y: 300 }, { x: p.at('what').cx, y: p.at('what').y - 6 }, { bend: -0.2 }),
				arrow({ x: 330, y: 745 }, { x: p.at('when').cx, y: p.at('when').cy + 72 }, { bend: 0.2 }),
				arrow({ x: 760, y: 745 }, { x: p.at('who').cx, y: p.at('who').cy + 82 }, { bend: -0.2 }),
				caption(say('Dasselbe, nur *in ruhig*', 'Same plan, *less noise*'), { x: 540, y: 100, size: 92, kind: 'shout', rotate: -2 }),
				caption(say('Was?', 'What?'), { x: 250, y: 262, size: 76 }),
				caption(say('Bis wann?', 'By when?'), { x: 290, y: 780, size: 76 }),
				caption(say('Wer?', 'Who?'), { x: 760, y: 780, size: 76 })
			]
		};
	},
	async 'start-projects'(app) {
		const { say, t } = app;
		const page = await app.phone('mila', 390, 844);
		await app.go(page, '/m/projects');
		const tile = (name) => page.locator('main a, main li').filter({ hasText: name }).last();
		const first = await tile(t.film).boundingBox();
		const area = { x: 6, y: first.y - 28, width: 378, height: 444 };
		const p = place(await shoot(page, area), { x: 80, y: 225, width: 860, rotate: 2 });
		return {
			size: { w: 1080, h: 1240, ground: 'mint' },
			layers: [
				p.html,
				caption(say(['Geht auch ohne Party'], ['Works without a party, too']), { x: 540, y: 110, size: say(92, 78), kind: 'shout', rotate: -2 }),
				sticker(930, 1105, 230, 8, true)
			]
		};
	},

	// ---------------------------------------------------------------- The board
	async 'board-flow'(app) {
		const { say, refs } = app;
		const page = await app.desktop('mila', 2000, 760);
		await app.go(page, '/p/FILM/board');
		const cols = page.locator('[data-column-id]');
		const [a, b] = [await cols.nth(2).boundingBox(), await cols.nth(4).boundingBox()];
		const area = { x: a.x - 8, y: a.y - 6, width: b.x + b.width - a.x + 16, height: 372 };
		const p = place(await shoot(page, area, { a: cols.nth(2), b: cols.nth(3), c: cols.nth(4) }), { x: 40, y: 285, width: 1000 });
		const x = (n) => p.at(n).cx;
		return {
			size: { w: 1080, h: 890, ground: 'sky' },
			layers: [
				p.html,
				caption(say('Alles wandert *nach rechts*', 'Everything moves *right*'), { x: 540, y: 90, size: 82, kind: 'shout', rotate: -1.5 }),
				caption(say('Kann los', 'Ready'), { x: x('a'), y: 215, size: 54 }),
				caption(say('Läuft', 'Doing'), { x: x('b'), y: 215, size: 54, kind: 'honey' }),
				caption(say('Fertig', 'Done'), { x: x('c'), y: 215, size: 54, kind: 'ink' }),
				arrow({ x: 90, y: 790 }, { x: 975, y: 790 }, { bend: 0.05, width: 24 })
			]
		};
	},
	async 'board-drag'(app) {
		const { say, refs, t } = app;
		const page = await app.desktop('mila', 1800, 760);
		await app.go(page, '/p/FILM/board');
		const cols = page.locator('[data-column-id]');
		const card = page.locator('[data-card-id]').filter({ hasText: t.snacks }).first();
		const from = await card.boundingBox();
		const to = await cols.nth(3).boundingBox();
		await page.mouse.move(from.x + 90, from.y + 30);
		await page.mouse.down();
		await page.mouse.move(from.x + 200, from.y + 60, { steps: 8 });
		await page.mouse.move(to.x + 70, from.y + 70, { steps: 12 });
		await page.waitForTimeout(500);
		const a = await cols.nth(2).boundingBox();
		const area = { x: a.x - 8, y: a.y - 6, width: to.x + to.width - a.x + 16, height: 470 };
		const p = place(await shoot(page, area), { x: 40, y: 220, width: 1000, height: 780 });
		await page.keyboard.press('Escape');
		await page.mouse.up();
		return {
			size: { w: 1080, h: 1040, ground: 'coral' },
			layers: [
				p.html,
				caption(say('Karte packen, *rüberziehen*', 'Grab a card, *drag it over*'), { x: 540, y: 100, size: 80, kind: 'shout', rotate: -1.5 }),
				arrow({ x: 250, y: 545 }, { x: 640, y: 590 }, { bend: 0.4, width: 20 })
			]
		};
	},
	async 'board-add'(app) {
		const { say } = app;
		const page = await app.desktop('mila', 1800, 760);
		await app.go(page, '/p/FILM/board');
		const col = page.locator('[data-column-id]').first();
		await col.locator('button').filter({ hasText: say('Aufgabe hinzufügen', 'Add') }).click();
		await page.keyboard.type(say('Popcornmaschine??', 'Popcorn machine??'));
		await page.waitForTimeout(300);
		const shot = await shoot(page, { ...(await col.boundingBox()), height: 262 }, { field: col.locator('input, textarea').first(), enter: col.locator('kbd').first() });
		const p = place(shot, { x: 150, y: 210, width: 850, rotate: 1 });
		return {
			size: { w: 1080, h: 1040, ground: 'grape' },
			layers: [
				p.html,
				step(1, 95, p.at('field').cy),
				step(2, 95, p.at('enter').cy + 14),
				caption(say('Idee? *Sofort rein damit*', 'Got an idea? *Put it in*'), { x: 540, y: 100, size: 84, kind: 'shout', rotate: -1.5 })
			]
		};
	},

	// ---------------------------------------------------------------- On the phone
	async 'phone-1'(app) {
		const page = await app.phone('mila');
		await app.go(page, '/m/FILM/todo');
		const p = await screen(page, { plus: page.getByRole('button', { name: app.say('Neue Aufgabe', 'New task') }).last() });
		return {
			size: story('grape'),
			layers: [
				p.html,
				bars(1, 3),
				ring(p.at('plus'), { pad: 14 }),
				arrow({ x: 330, y: 1000 }, { x: p.at('plus').x - 30, y: p.at('plus').cy }, { bend: 0.25 }),
				caption(app.say(['Idee im Bus?', 'Plus tippen.'], ['Idea on the bus?', 'Tap the plus.']), { x: 310, y: 935, size: 66 })
			]
		};
	},
	async 'phone-2'(app) {
		const page = await app.phone('mila');
		await app.go(page, '/m/FILM/todo');
		await page.getByRole('button', { name: app.say('Neue Aufgabe', 'New task') }).last().click();
		await page.waitForTimeout(500);
		await page.keyboard.type(app.say('Popcornmaschine??', 'Popcorn machine??'));
		await page.waitForTimeout(300);
		return {
			size: story('grape'),
			layers: [(await screen(page)).html, bars(2, 3), caption(app.say(['Reinschreiben.', 'Ein Wort reicht.'], ['Write it down.', 'One word will do.']), { x: 360, y: 330, size: 70 })]
		};
	},
	async 'phone-3'(app) {
		const page = await app.phone('finn');
		await app.go(page, '/m/FILM/todo');
		// The hint about swiping says it already; without it there is room.
		await page.getByRole('button', { name: app.say('Alles klar', 'Got it') }).click();
		const row = page.locator('main li').filter({ hasText: app.t.snacks }).last();
		const b = await row.boundingBox();
		const touch = await page.context().newCDPSession(page);
		const send = (type, x) => touch.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y: b.y + b.height / 2 }] });
		await send('touchStart', b.x + 40);
		for (let x = 50; x <= 190; x += 10) await send('touchMove', b.x + x);
		await page.waitForTimeout(250);
		const p = await screen(page, { row });
		const y = p.at('row').cy;
		return {
			size: story('grape'),
			layers: [
				p.html,
				bars(3, 3),
				arrow({ x: 90, y: y + 105 }, { x: 500, y: y + 105 }, { bend: 0.06, width: 20 }),
				caption(app.say(['Erledigt?', 'Wegwischen.'], ['Done?', 'Swipe it away.']), { x: 300, y: y + 245, size: 66 })
			]
		};
	},

	// ---------------------------------------------------------------- Getting started
	async 'first-project'(app) {
		const { say } = app;
		const page = await app.phone('mila', 390, 844);
		await app.go(page, '/m/projects');
		await page.getByRole('button', { name: say('Neues Projekt', 'New project') }).first().click();
		await page.waitForTimeout(500);
		const sheet = page.getByRole('dialog');
		await sheet.getByRole('textbox').first().fill(say('Pizza-Turnier', 'Pizza contest'));
		await page.waitForTimeout(300);
		const box = await sheet.boundingBox();
		const [name, key] = [sheet.getByRole('textbox').nth(0), sheet.getByRole('textbox').nth(1)];
		const go = sheet.getByRole('button', { name: say('Projekt anlegen', 'Create project') });
		const p = place(await shoot(page, { ...box, height: box.height }, { name, key, go }), { x: 150, y: 200, width: 850, rotate: -1 });
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 60, ground: 'coral' },
			layers: [
				p.html,
				step(1, 95, p.at('name').cy),
				step(2, 95, p.at('go').cy),
				caption(say('In *10 Sekunden* fertig', 'Takes *10 seconds*'), { x: 540, y: 96, size: 88, kind: 'shout', rotate: -1.5 }),
				caption(say('macht sich selbst', 'fills itself in'), { x: 760, y: p.at('key').cy, size: 46, kind: 'honey', rotate: 3 })
			]
		};
	},
	async 'first-people'(app) {
		const { say } = app;
		const page = await app.phone('mila', 390, 900);
		await app.go(page, '/m/FILM/settings#members');
		const row = (n) => page.getByText(`${n}@example.org`).first();
		const [a, b] = [await row('emre').boundingBox(), await row('finn').boundingBox()];
		const p = place(await shoot(page, { x: 8, y: a.y - 40, width: 374, height: b.y - a.y + 126 }), { x: 90, y: 230, width: 900, rotate: 1.5 });
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 70, ground: 'mint' },
			layers: [p.html, caption(say('Hol *die anderen* dazu', 'Bring *your people*'), { x: 540, y: 104, size: 90, kind: 'shout', rotate: -1.5 })]
		};
	},

	// ---------------------------------------------------------------- Up next
	async 'next-now'(app) {
		const { say, t } = app;
		const page = await app.phone('finn', 390, 844);
		await app.go(page, '/m/FILM/todo');
		const card = page.locator('main article').filter({ hasText: t.wood }).first();
		const p = place(await shoot(page, card, { why: card.getByText(/^\s*(Wichtig|Important)/).first() }, [6, 6]), { x: 70, y: 250, width: 940, rotate: -1.5 });
		const why = p.at('why');
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 230, ground: 'honey' },
			layers: [
				p.html,
				marker(why),
				caption(say('Und was mach ich *jetzt*?', 'So what do I do *now*?'), { x: 540, y: 110, size: 84, kind: 'shout', rotate: -1.5 }),
				arrow({ x: 330, y: p.bottom + 90 }, { x: 250, y: why.y + why.h + 14 }, { bend: 0.3 }),
				caption(say('Sogar mit Begründung', 'It even tells you why'), { x: 560, y: p.bottom + 135, size: 66 })
			]
		};
	},
	async 'next-wait'(app) {
		const { say, refs } = app;
		const page = await app.phone('emre', 390, 1100);
		await app.go(page, '/m/FILM/todo');
		await page.getByRole('button', { name: /Wartet noch|Still waiting/ }).click();
		await page.waitForTimeout(600);
		const card = page.locator('main li').filter({ hasText: refs.test }).last();
		const p = place(await shoot(page, card, { by: card.getByText(refs.screen).first() }, [4, 4]), { x: 60, y: 260, width: 960, rotate: 1.5 });
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 230, ground: 'sky' },
			layers: [
				p.html,
				caption(say('Geht *noch nicht*', '*Can’t* do this yet'), { x: 540, y: 112, size: 96, kind: 'shout', rotate: -1.5 }),
				arrow({ x: 540, y: p.bottom + 90 }, { x: p.at('by').cx + 130, y: p.at('by').cy + 52 }, { bend: -0.2 }),
				caption(say('Erst die beiden', 'These two first'), { x: 540, y: p.bottom + 135, size: 70 })
			]
		};
	},

	// ---------------------------------------------------------------- Big things in small pieces
	async 'split-steps'(app) {
		const { say, refs } = app;
		const page = await app.phone('mila', 390, 1100);
		await app.go(page, `/m/FILM/board?task=${refs.screen}`);
		const head = page.getByText(say('Teilaufgaben', 'Subtasks'), { exact: true }).last();
		const a = await head.boundingBox();
		// The heading and its three rows.
		const p = place(await shoot(page, { x: 10, y: a.y - 14, width: 370, height: 262 }), { x: 60, y: 420, width: 960, rotate: 1 });
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 60, ground: 'grape' },
			layers: [
				caption(say('„Leinwand bauen“', '“Build the screen”'), { x: 360, y: 90, size: 72, rotate: -3 }),
				caption(say('uff', 'ugh'), { x: 850, y: 90, size: 72, kind: 'red', rotate: 5 }),
				arrow({ x: 700, y: 175 }, { x: 760, y: 395 }, { bend: -0.25, width: 18 }),
				caption(say('Drei *kleine* Schritte', 'Three *small* steps'), { x: 385, y: 270, size: 72, kind: 'shout', rotate: -1.5 }),
				p.html
			]
		};
	},
	async 'split-list'(app) {
		const { say, refs } = app;
		const page = await app.phone('mila', 390, 1100);
		await app.go(page, '/m/FILM/board');
		const card = page.locator(`[data-card="${refs.invite}"]`);
		const small = await shoot(page, card, { count: card.getByText(/^\s*3\/6/).first() }, 3);
		await app.go(page, `/m/FILM/board?task=${refs.invite}`);
		const boxes = page.locator('.md-check');
		const [a, b] = [await boxes.first().boundingBox(), await boxes.last().boundingBox()];
		const list = place(await shoot(page, { x: a.x - 14, y: a.y - 14, width: 290, height: b.y - a.y + 48 }), { x: 50, y: 210, width: 740, rotate: -2 });
		const p = place(small, { x: 330, y: list.bottom - 70, width: 700, rotate: 2 });
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 60, ground: 'mint' },
			layers: [
				list.html,
				p.html,
				ring(p.at('count'), { pad: 12 }),
				arrow({ x: 925, y: 380 }, { x: p.at('count').x + p.at('count').w + 48, y: p.at('count').cy }, { bend: -0.3 }),
				caption(say('Haken dran', 'Tick, tick, tick'), { x: 540, y: 100, size: 96, kind: 'shout', rotate: -1.5 }),
				caption(say(['Die Karte', 'zählt mit'], ['The card', 'keeps count']), { x: 885, y: 310, size: 60 })
			]
		};
	},

	// ---------------------------------------------------------------- Who does what
	async 'team-who'(app) {
		const { say, refs } = app;
		const page = await app.phone('mila', 390, 1000);
		await app.go(page, `/m/FILM/board?task=${refs.screen}`);
		await page.getByText(say('Mila und Finn', 'Mila and Finn')).first().click();
		await page.waitForTimeout(500);
		const zoe = page.getByText('Zoe', { exact: true }).last();
		const [a, b] = [await page.getByText(say('Mila und Finn', 'Mila and Finn')).first().boundingBox(), await zoe.boundingBox()];
		const p = place(await shoot(page, { x: 6, y: a.y - 14, width: 200, height: b.y - a.y + 46 }), { x: 60, y: 220, width: 780, rotate: -1 });
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 60, ground: 'sky' },
			layers: [
				p.html,
				caption(say('„Irgendwer“ ist *niemand*', '“Someone” means *no one*'), { x: 540, y: 104, size: say(82, 78), kind: 'shout', rotate: -1.5 }),
				caption(say(['Auch zwei', 'geht'], ['Two is', 'fine, too']), { x: 880, y: 560, size: 70, rotate: 4 })
			]
		};
	},
	async 'team-talk'(app) {
		const { say, refs, t } = app;
		const page = await app.phone('mila', 390, 1000);
		await app.go(page, `/m/FILM/board?task=${refs.projector}`);
		const [q, r] = [page.getByText(t.comment.split(' ').slice(-1)[0]).last(), page.getByText(t.reply).last()];
		await r.scrollIntoViewIfNeeded();
		await page.waitForTimeout(300);
		const [a, b] = [await q.boundingBox(), await r.boundingBox()];
		const p = place(await shoot(page, { x: 8, y: a.y - 66, width: 374, height: b.y - a.y + 108 }), { x: 60, y: 330, width: 960, rotate: 1 });
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 70, ground: 'grape' },
			layers: [p.html, caption(say(['Fragen da stellen,', '*wo sie hingehören*'], ['Ask right there,', '*on the task*']), { x: 540, y: 150, size: 88, kind: 'shout', rotate: -1.5 })]
		};
	},

	// ---------------------------------------------------------------- Deciding
	async 'decide-versus'(app) {
		const { say, t } = app;
		const page = await app.phone('zoe', 390, 844);
		await app.go(page, '/m/FILM/decisions');
		const option = (text) => page.locator('main').getByText(text, { exact: true }).last();
		const part = async (title, text) => {
			const [a, b] = [await option(title).boundingBox(), await option(text).boundingBox()];
			return shoot(page, { x: a.x - 62, y: a.y - 14, width: 250, height: b.y + b.height - a.y + 30 });
		};
		const one = place(await part(t.garage, t.garageText), { x: 50, y: 250, width: 800, rotate: -2 });
		const two = place(await part(t.living, t.livingText), { x: 230, y: one.bottom + 60, width: 800, rotate: 2 });
		return {
			size: { w: 1080, h: Math.round(two.bottom) + 60, ground: 'coral' },
			layers: [
				one.html,
				two.html,
				caption(t.where, { x: 540, y: 116, size: 96, kind: 'shout', rotate: -1.5 }),
				caption('VS', { x: 800, y: one.bottom + 25, size: 120, kind: 'honey', rotate: -6 })
			]
		};
	},
	async 'decide-open'(app) {
		const { say } = app;
		const p = await fork(app);
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 190, ground: 'honey' },
			layers: [
				p.html,
				caption(say('Vorher: *alles wartet*', 'Before: *it all waits*'), { x: 540, y: 100, size: 88, kind: 'shout', rotate: -1.5 }),
				caption(say('Kommt drauf an', 'It depends'), { x: 540, y: p.bottom + 95, size: 62 })
			]
		};
	},
	async 'decide-done'(app) {
		const { say, decision, as } = app;
		await as.zoe('POST', `/decisions/${decision.id}/decide`, { option_id: decision.options[0].id });
		const p = await fork(app);
		await as.zoe('POST', `/decisions/${decision.id}/reopen`);
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 190, ground: 'mint' },
			layers: [
				p.html,
				caption(say('Nachher: *Garage!*', 'After: *garage!*'), { x: 540, y: 100, size: 92, kind: 'shout', rotate: -1.5 }),
				caption(say('Die Eltern dürfen bleiben', 'The parents may stay'), { x: 540, y: p.bottom + 95, size: 62 })
			]
		};
	},

	// ---------------------------------------------------------------- Shopping
	async 'shop-list'(app) {
		const { say, t, as, ids } = app;
		const page = await app.phone('finn', 390, 844);
		await app.go(page, '/m/FILM/shopping');
		await page.locator('main li').first().getByRole('checkbox').click();
		await page.waitForTimeout(900);
		const sum = page.getByText(/^\s*£?\d+[.,]\d\d\s*€?\s*$/).first();
		const top = await sum.boundingBox();
		const last = await page.getByText(t.buy[3][0]).last().boundingBox();
		const p = place(await shoot(page, { x: 0, y: top.y - 14, width: 390, height: last.y - top.y + 66 }, { sum }), { x: 60, y: 230, width: 960 });
		const [popcorn] = await as.finn('GET', `/tasks/${ids.snacks}/shopping-items`);
		await as.finn('PATCH', `/shopping-items/${popcorn.id}`, { state: 'open' });
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 60, ground: 'honey' },
			layers: [
				p.html,
				ring(p.at('sum'), { pad: 14 }),
				arrow({ x: 640, y: 190 }, { x: p.at('sum').x - 28, y: p.at('sum').cy - 8 }, { bend: 0.25 }),
				caption(say('Der Zettel, der *mitrechnet*', 'A list that *does the maths*'), { x: 540, y: 100, size: say(78, 80), kind: 'shout', rotate: -1.5 })
			]
		};
	},

	// ---------------------------------------------------------------- Dates
	async 'dates-line'(app) {
		const { say, t } = app;
		const page = await app.phone('mila', 430, 1000);
		await app.go(page, '/m/FILM/timeline');
		const today = page.getByText(say('Heute', 'Today'), { exact: true }).last();
		const [a, b] = [await today.boundingBox(), await page.getByText(t.test).first().boundingBox()];
		const p = place(await shoot(page, { x: 0, y: a.y - 74, width: 430, height: b.y - a.y + 110 }, { today }), { x: 40, y: 220, width: 1000 });
		const at = p.at('today');
		return {
			size: { w: 1080, h: Math.round(p.bottom) + 60, ground: 'sky' },
			layers: [
				p.html,
				caption(say('Passt das *noch rein*?', 'Will it *all fit*?'), { x: 540, y: 104, size: 92, kind: 'shout', rotate: -1.5 }),
				ring(at, { pad: 14 }),
				caption(say('Du bist hier', 'You are here'), { x: 250, y: at.cy + 6, size: 46, kind: 'honey' }),
				caption(say('Film ab!', 'Showtime!'), { x: 890, y: p.bottom - 190, size: 60, kind: 'ink', rotate: -4 }),
				arrow({ x: 900, y: p.bottom - 240 }, { x: 895, y: at.cy + 60 }, { bend: 0.12 })
			]
		};
	},

	// ---------------------------------------------------------------- The assistant
	'assistant-ask': (app) =>
		app.withAssistant(async () => {
			const { say, t } = app;
			const { page, button, panel, said } = await ask(app, t.ask);
			const [box, a, b] = [await panel.boundingBox(), await said.boundingBox(), await panel.locator('ol li').last().boundingBox()];
			const chat = await shoot(page, { x: box.x + 2, y: a.y - 16, width: box.width - 4, height: b.y + b.height - a.y + 38 });
			const small = place(button, { x: 80, y: 220, width: 400, rotate: -2 });
			const p = place(chat, { x: 60, y: small.bottom + 80, width: 960, rotate: 1 });
			return {
				size: { w: 1080, h: Math.round(p.bottom) + 60, ground: 'grape' },
				layers: [
					p.html,
					small.html,
					arrow({ x: 530, y: small.bottom - 50 }, { x: 760, y: p.bottom - p.shot.h * p.scale - 4 }, { bend: -0.3, width: 18 }),
					caption(say('Frag doch *einfach*', '*Just* ask'), { x: 540, y: 104, size: 96, kind: 'shout', rotate: -1.5 })
				]
			};
		}),
	'assistant-card': (app) =>
		app.withAssistant(async () => {
			const { say, t } = app;
			const { page, panel } = await ask(app, t.askPlan);
			const card = panel.locator('section[data-state]');
			const apply = card.getByRole('button', { name: say('Übernehmen', 'Apply') });
			const before = await shoot(page, card, { apply }, 3);
			await apply.click();
			const undo = card.getByRole('button', { name: say('Rückgängig', 'Undo') });
			await undo.waitFor();
			await page.waitForTimeout(500);
			const after = await shoot(page, card.locator('footer'), { undo });
			await undo.click();
			await card.and(page.locator('[data-state="undone"]')).waitFor();
			const one = place(before, { x: 150, y: 210, width: 860, rotate: -1 });
			const two = place(after, { x: 150, y: one.bottom + 70, width: 860, rotate: 1 });
			return {
				size: { w: 1080, h: Math.round(two.bottom) + 60, ground: 'mint' },
				layers: [
					one.html,
					two.html,
					step(1, 95, one.at('apply').cy),
					step(2, 95, two.at('undo').cy),
					caption(say('Lass ihn *mitplanen*', 'Let it *plan with you*'), { x: 540, y: 100, size: 92, kind: 'shout', rotate: -1.5 }),
					caption(say('Doch nicht?', 'Changed your mind?'), { x: say(760, 795), y: two.at('undo').cy + say(0, 6), size: say(60, 41), kind: 'honey', rotate: 3 })
				]
			};
		})
};
