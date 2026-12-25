/** What the device does around the app: the on-screen keyboard, installing, being woken up. */

/**
 * iOS lays its keyboard over the page without telling the layout. `--keyboard` is the height it
 * hides; sheets and the task panel end above it. Android shrinks the page by itself
 * (`interactive-widget=resizes-content` in app.html), and the value stays 0. iOS may also push the page
 * up to show the field: `--view-top` is how much of its top is then out of sight.
 */
export function watchKeyboard(): () => void {
	const view = window.visualViewport;
	const root = document.documentElement;
	if (!view || !window.matchMedia('(pointer: coarse)').matches) return () => {};
	let before = innerHeight;
	const apply = () => {
		// Zoomed in, the visible part is smaller for another reason.
		const hidden = view.scale > 1.01 ? 0 : hiddenByKeyboard(innerHeight, view);
		const room = innerHeight - hidden;
		if (room < before) requestAnimationFrame(showCaret);
		before = room;
		root.style.setProperty('--keyboard', `${hidden}px`);
		root.style.setProperty(
			'--view-top',
			`${hidden ? Math.max(0, Math.round(view.offsetTop)) : 0}px`
		);
		root.toggleAttribute('data-keyboard', hidden > 0);
	};
	view.addEventListener('resize', apply);
	view.addEventListener('scroll', apply);
	// Turning tells the two heights one after the other; what was read in between must not stay.
	window.addEventListener('resize', apply);
	return () => {
		view.removeEventListener('resize', apply);
		view.removeEventListener('scroll', apply);
		window.removeEventListener('resize', apply);
		root.style.removeProperty('--keyboard');
		root.style.removeProperty('--view-top');
		root.removeAttribute('data-keyboard');
	};
}

/** The place one types at, after the keyboard has taken the lower half of a sheet or panel. */
function showCaret() {
	const field = document.activeElement;
	if (!isTextField(field)) return;
	const node = document.getSelection()?.focusNode;
	const line = node instanceof HTMLElement ? node : node?.parentElement;
	// In rich text the field may be longer than the screen: the line counts.
	const target = line && field?.contains(line) ? line : field;
	target?.scrollIntoView({ block: 'nearest' });
}

/** Browser bars that come and go hide less than this. */
const SMALLEST_KEYBOARD = 120;

export function hiddenByKeyboard(
	height: number,
	view: Pick<VisualViewport, 'height' | 'offsetTop'>
): number {
	const hidden = Math.round(height - view.height - view.offsetTop);
	return hidden < SMALLEST_KEYBOARD ? 0 : hidden;
}

/** A field one types into, so the keyboard comes up. */
export function isTextField(el: EventTarget | null): boolean {
	return (
		el instanceof HTMLElement &&
		el.matches(
			'textarea, [contenteditable=""], [contenteditable="true"], input:not([type=checkbox], [type=radio], [type=file], [type=button], [type=submit], [type=range], [type=color])'
		)
	);
}

/** Run when the app comes back to the front, with how long it was away. */
export function onWake(run: (awayMs: number) => void): () => void {
	let since = document.visibilityState === 'hidden' ? Date.now() : null;
	const change = () => {
		if (document.visibilityState === 'hidden') since = Date.now();
		else if (since !== null) {
			const away = Date.now() - since;
			since = null;
			run(away);
		}
	};
	document.addEventListener('visibilitychange', change);
	return () => document.removeEventListener('visibilitychange', change);
}

/** Chrome's offer to install the app; it comes as an event and can be used once. */
interface InstallPrompt extends Event {
	prompt(): Promise<unknown>;
	userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}
let offer = $state.raw<InstallPrompt | null>(null);
if (typeof window !== 'undefined') {
	window.addEventListener('beforeinstallprompt', (e) => {
		e.preventDefault();
		offer = e as InstallPrompt;
	});
	window.addEventListener('appinstalled', () => (offer = null));
}
export const install = {
	get available(): boolean {
		return offer !== null;
	},
	get isApple(): boolean {
		return /iPhone|iPad|iPod/.test(navigator.userAgent);
	},
	async run(): Promise<void> {
		const e = offer;
		offer = null;
		await e?.prompt();
	}
};
