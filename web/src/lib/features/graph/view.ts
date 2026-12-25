/** The map-like view on the graph: a scale and an offset. Pure functions. */

/** A graph point p is on screen at `p * k + (x, y)`. */
export interface View {
	x: number;
	y: number;
	k: number;
}
export interface Box {
	width: number;
	height: number;
}

export const MIN_ZOOM = 0.15;
export const MAX_ZOOM = 1.75;
/** Below this the cards switch to a large title only, so they stay readable. */
export const COMPACT_ZOOM = 0.62;
/** The same with one task in focus, where the small cards would leave the space unused. */
export const COMPACT_ZOOM_FOCUS = 0.85;
/** The first look does not go smaller than this; one pans instead. */
export const READABLE_ZOOM = 0.5;
/** On a phone smaller cards are no reading: rather a part of the picture, from its first card on. */
export const READABLE_ZOOM_PHONE = 0.75;
/** On a phone lying on its side, where the large titles serve up to `COMPACT_ZOOM_FOCUS`. */
export const READABLE_ZOOM_LYING = 0.6;
const PAD = 32;
/** The same where the height is precious. */
export const PAD_LYING = 12;

const clamp = (n: number, lo: number, hi: number) => Math.min(Math.max(n, lo), hi);

/** Zoom to a scale while the point (px, py) on screen stays where it is. */
export function zoomAt(v: View, k: number, px: number, py: number): View {
	const next = clamp(k, MIN_ZOOM, MAX_ZOOM);
	const f = next / v.k;
	return { k: next, x: px - (px - v.x) * f, y: py - (py - v.y) * f };
}

/** Show everything, centred; where `min` keeps it from fitting, start at the left and top. */
export function fit(content: Box, frame: Box, min = MIN_ZOOM, pad = PAD): View {
	const k = clamp(
		Math.min(
			(frame.width - 2 * pad) / Math.max(content.width, 1),
			(frame.height - 2 * pad) / Math.max(content.height, 1)
		),
		min,
		1
	);
	const place = (size: number, room: number) =>
		size * k + 2 * pad <= room ? (room - size * k) / 2 : pad;
	return { k, x: place(content.width, frame.width), y: place(content.height, frame.height) };
}

/**
 * The first look where the picture is larger than the screen: not smaller than `min`, with the
 * first card in the middle as far as the picture reaches.
 */
export function startAt(
	card: Box & { x: number; y: number },
	content: Box,
	frame: Box,
	min: number,
	pad = PAD
): View {
	const v = fit(content, frame, min, pad);
	const place = (from: number, size: number, all: number, room: number, fitted: number) =>
		all * v.k + 2 * pad <= room
			? fitted
			: clamp(room / 2 - (from + size / 2) * v.k, room - pad - all * v.k, pad);
	return {
		k: v.k,
		x: place(card.x, card.width, content.width, frame.width, v.x),
		y: place(card.y, card.height, content.height, frame.height, v.y)
	};
}

/** Keep a corner of the content on screen, so one cannot lose it. */
export function keepInSight(v: View, content: Box, frame: Box): View {
	const margin = 80;
	return {
		k: v.k,
		x: clamp(v.x, margin - content.width * v.k, frame.width - margin),
		y: clamp(v.y, margin - content.height * v.k, frame.height - margin)
	};
}

/** Move as little as needed to bring a card into the frame (minus what covers its right side). */
export function reveal(
	v: View,
	card: Box & { x: number; y: number },
	frame: Box,
	coveredRight = 0
): View {
	const move = (from: number, size: number, room: number) => {
		const pad = Math.min(24, Math.max(0, (room - size) / 2));
		if (from < pad) return pad - from;
		return from + size > room - pad ? room - pad - (from + size) : 0;
	};
	return {
		k: v.k,
		x: v.x + move(card.x * v.k + v.x, card.width * v.k, frame.width - coveredRight),
		y: v.y + move(card.y * v.k + v.y, card.height * v.k, frame.height)
	};
}

/** From how far inside the frame a drawn arrow pulls the picture along, and how fast at the most. */
const EDGE = 56;
const EDGE_SPEED = 0.7;

/**
 * The picture while an arrow is drawn to the edge of the frame (`p`), `ms` later: it moves along,
 * faster towards the edge and beyond it, until its own end is in sight.
 */
export function pullAlong(
	v: View,
	p: { x: number; y: number },
	content: Box,
	frame: Box,
	ms: number
): View {
	const pull = (from: number, at: number, size: number, room: number) => {
		const edge = Math.min(EDGE, room / 4);
		const near = at < edge ? edge - at : at > room - edge ? room - edge - at : 0;
		const to = from + clamp(near / edge, -1, 1) * EDGE_SPEED * ms;
		if (near > 0) return Math.min(to, Math.max(from, PAD));
		return Math.max(to, Math.min(from, room - PAD - size * v.k));
	};
	return {
		k: v.k,
		x: pull(v.x, p.x, content.width, frame.width),
		y: pull(v.y, p.y, content.height, frame.height)
	};
}

/**
 * What a wheel event means: a mouse wheel and the pinch of a trackpad (sent with ctrl) zoom,
 * two fingers on a trackpad pan.
 */
export function wheelMeaning(e: {
	ctrlKey: boolean;
	metaKey: boolean;
	deltaX: number;
	deltaY: number;
	deltaMode: number;
}): 'zoom' | 'pan' {
	if (e.ctrlKey || e.metaKey) return 'zoom';
	const notch = e.deltaMode !== 0 || (Math.abs(e.deltaY) >= 50 && Number.isInteger(e.deltaY));
	return e.deltaX === 0 && notch ? 'zoom' : 'pan';
}
