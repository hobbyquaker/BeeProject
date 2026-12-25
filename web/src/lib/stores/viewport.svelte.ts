import { screenSize } from './screen.svelte';

/**
 * The one breakpoint the views share (D-17). `viewport.isMobile` is true below 768 px,
 * the same width as the `phone:` Tailwind variant and Tailwind's `md:`.
 */
export const MOBILE_MAX_WIDTH = 767.98;

function watch(query: string, initial = false) {
	let matches = $state(initial);
	if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
		const mq = window.matchMedia(query);
		matches = mq.matches;
		mq.addEventListener('change', (e) => (matches = e.matches));
	}
	return {
		get value() {
			return matches;
		}
	};
}

const mobile = watch(`(max-width: ${MOBILE_MAX_WIDTH}px)`);
const touch = watch('(pointer: coarse)');
const standalone = watch('(display-mode: standalone)');

export const viewport = {
	/** Phone width: use the phone layout. */
	get isMobile(): boolean {
		return mobile.value;
	},
	/** A phone's screen, upright or on its side. */
	get isPhone(): boolean {
		return mobile.value || (touch.value && screenSize.low);
	},
	/** The primary pointer is a finger. */
	get isTouch(): boolean {
		return touch.value;
	},
	/** Running as an installed app (PWA). */
	get isStandalone(): boolean {
		return standalone.value;
	}
};
