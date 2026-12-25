/** Without a movement for this long the page counts as loaded. */
const QUIET = 4000;

/** What scrolls the element: its place is measured in there, so a panel sliding in is no movement. */
function scrollerOf(el: Element): Element {
	for (let up = el.parentElement; up; up = up.parentElement)
		if (/auto|scroll/.test(getComputedStyle(up).overflowY)) return up;
	return document.documentElement;
}

/**
 * Goes to the target of a link (`#section`) and stays with it while the page around it is still
 * loading: what grows above pushes it away, and it only gets to the top once there is enough below.
 * Waits for a target that is not there yet. Ends when somebody scrolls, points or types, or when
 * nothing has moved for a while. `nearest` only keeps it in sight.
 */
export function stayAt(
	find: () => Element | null | undefined,
	block: 'start' | 'nearest' = 'start'
): () => void {
	const done = new AbortController();
	const stop = () => done.abort();
	for (const type of ['wheel', 'touchstart', 'pointerdown', 'keydown'])
		window.addEventListener(type, stop, { signal: done.signal, capture: true, passive: true });

	let goal: Element | null | undefined;
	let scroller: Element = document.documentElement;
	let place = NaN;
	let room = NaN;
	const placeOf = (el: Element) =>
		el.getBoundingClientRect().top - scroller.getBoundingClientRect().top;
	const roomIn = (el: Element) => el.scrollHeight - el.clientHeight;
	let until = performance.now() + QUIET;
	const look = () => {
		if (done.signal.aborted) return;
		const now = performance.now();
		const found = find();
		if (found && found !== goal) {
			goal = found;
			scroller = scrollerOf(found);
			place = NaN;
		}
		if (found && !(Math.abs(placeOf(found) - place) <= 1 && roomIn(scroller) === room)) {
			found.scrollIntoView({ block });
			place = placeOf(found);
			room = roomIn(scroller);
			until = now + QUIET;
		}
		if (now < until) requestAnimationFrame(look);
		else stop();
	};
	look();
	return stop;
}
