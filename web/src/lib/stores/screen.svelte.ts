/**
 * How the screen lies. The phone layout is for narrow screens (below 768 px) and for touch screens with
 * little height; inside it, one with little height and some width is lying: the areas are a rail at the
 * left and the board shows several columns. Only the size counts, not the device, so a low window
 * on a computer gets the same.
 */
import { isTextField } from '$lib/features/mobile/device.svelte';

export interface ScreenSize {
	width: number;
	height: number;
}

/** Less height than this is a phone on its side: the highest have about 440 px, a small tablet 600. */
export const LOW = 500;
/**
 * From this width on a low screen is lying. An upright phone is narrower, so it stays upright when
 * the keyboard takes half of its height (Android shrinks the page).
 */
export const WIDE = 560;

export const isLow = (s: ScreenSize) => s.height < LOW;
export const isLying = (s: ScreenSize) => isLow(s) && s.width >= WIDE;

/** Lower, as wide as before, and somebody is typing: that is the keyboard, the screen has not been turned. */
export const isKeyboard = (before: ScreenSize, now: ScreenSize, typing: boolean) =>
	typing && now.width === before.width && now.height < before.height;

const measure = (): ScreenSize => ({ width: innerWidth, height: innerHeight });

let size = $state.raw<ScreenSize>(
	typeof window === 'undefined' ? { width: 1280, height: 800 } : measure()
);
if (typeof window !== 'undefined')
	window.addEventListener('resize', () => {
		const now = measure();
		if (!isKeyboard(size, now, isTextField(document.activeElement))) size = now;
	});

export const screenSize = {
	get low(): boolean {
		return isLow(size);
	},
	get lying(): boolean {
		return isLying(size);
	}
};
