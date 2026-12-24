import '@testing-library/jest-dom/vitest';
import { vi } from 'vitest';

// jsdom has no matchMedia; the theme and viewport stores read it at import time.
if (!window.matchMedia) {
	window.matchMedia = (query: string) =>
		({
			matches: false,
			media: query,
			onchange: null,
			addEventListener: vi.fn(),
			removeEventListener: vi.fn(),
			addListener: vi.fn(),
			removeListener: vi.fn(),
			dispatchEvent: vi.fn()
		}) as unknown as MediaQueryList;
}

// bits-ui measures and scrolls; jsdom lacks these.
window.HTMLElement.prototype.scrollIntoView ??= vi.fn();
window.HTMLElement.prototype.hasPointerCapture ??= vi.fn(() => false);
globalThis.ResizeObserver ??= class {
	observe() {}
	unobserve() {}
	disconnect() {}
} as unknown as typeof ResizeObserver;

// jsdom has no Web Animations API; Svelte transitions call it.
window.Element.prototype.getAnimations ??= () => [];
window.Element.prototype.animate ??= function () {
	const animation = {
		cancel() {},
		finish() {},
		onfinish: null as null | (() => void),
		finished: Promise.resolve(),
		currentTime: 0,
		effect: null
	};
	queueMicrotask(() => animation.onfinish?.());
	return animation as unknown as Animation;
};
