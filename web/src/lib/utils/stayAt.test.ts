import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { stayAt } from './stayAt';

/** An element at `place` in the page; scrolling brings it to the top. */
function target(place: number) {
	const el = document.createElement('div');
	const state = { place, scrolled: 0, jumps: 0 };
	el.getBoundingClientRect = () => ({ top: state.place - state.scrolled }) as DOMRect;
	el.scrollIntoView = () => {
		state.scrolled = state.place;
		state.jumps++;
	};
	return { el, state };
}

describe('stayAt', () => {
	beforeEach(() => void vi.useFakeTimers());
	afterEach(() => void vi.useRealTimers());

	it('follows a target that is pushed away, and scrolls only then', () => {
		const { el, state } = target(500);
		stayAt(() => el);
		vi.advanceTimersByTime(200);
		expect(state.jumps).toBe(1);
		state.place = 700;
		vi.advanceTimersByTime(50);
		expect(state).toMatchObject({ scrolled: 700, jumps: 2 });
	});

	it('tries again when there is more below it', () => {
		const { el, state } = target(500);
		const box = document.createElement('div');
		box.style.overflowY = 'auto';
		box.append(el);
		document.body.append(box);
		let height = 600;
		Object.defineProperty(box, 'scrollHeight', { get: () => height });
		stayAt(() => el);
		vi.advanceTimersByTime(100);
		expect(state.jumps).toBe(1);
		height = 1500;
		vi.advanceTimersByTime(50);
		expect(state.jumps).toBe(2);
		box.remove();
	});

	it('waits for a target that comes later', () => {
		const { el, state } = target(300);
		let there = false;
		stayAt(() => (there ? el : null));
		vi.advanceTimersByTime(1000);
		there = true;
		vi.advanceTimersByTime(50);
		expect(state.jumps).toBe(1);
	});

	it.each(['wheel', 'touchstart', 'pointerdown', 'keydown'])('lets go at a %s', (type) => {
		const { el, state } = target(500);
		stayAt(() => el);
		window.dispatchEvent(new Event(type));
		state.place = 900;
		vi.advanceTimersByTime(500);
		expect(state.jumps).toBe(1);
	});

	it('ends when told to, and by itself once nothing moves', () => {
		const a = target(500);
		stayAt(() => a.el)();
		const b = target(500);
		stayAt(() => b.el);
		vi.advanceTimersByTime(5000);
		a.state.place = b.state.place = 900;
		vi.advanceTimersByTime(500);
		expect([a.state.jumps, b.state.jumps]).toEqual([1, 1]);
	});
});
