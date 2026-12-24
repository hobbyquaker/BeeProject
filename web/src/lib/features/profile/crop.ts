/**
 * The geometry of choosing a square detail of a picture: pure functions, in pixels of the
 * picture. The crop is the centre of the square and a zoom; at zoom 1 the square is as large
 * as the picture allows.
 */

export interface PictureSize {
	width: number;
	height: number;
}

export interface Crop {
	/** Centre of the square, in pixels of the picture. */
	x: number;
	y: number;
	/** 1 = the largest square that fits. */
	zoom: number;
}

/** The furthest one can zoom in, if the picture has the pixels for it. */
export const MAX_ZOOM = 5;
/** Never zoom in so far that the square has fewer pixels than this. */
const MIN_EDGE = 96;

const clamp = (v: number, min: number, max: number) => Math.min(Math.max(v, min), max);

export function maxZoom(p: PictureSize): number {
	return clamp(Math.min(p.width, p.height) / MIN_EDGE, 1, MAX_ZOOM);
}

/** The edge of the chosen square in pixels of the picture. */
export function edge(crop: Crop, p: PictureSize): number {
	return Math.min(p.width, p.height) / crop.zoom;
}

/** The same crop, with the zoom in range and the square inside the picture. */
export function clampCrop(crop: Crop, p: PictureSize): Crop {
	const zoom = clamp(crop.zoom, 1, maxZoom(p));
	const half = Math.min(p.width, p.height) / zoom / 2;
	return {
		zoom,
		x: clamp(crop.x, half, p.width - half),
		y: clamp(crop.y, half, p.height - half)
	};
}

/** The whole picture, centred. */
export function initialCrop(p: PictureSize): Crop {
	return { x: p.width / 2, y: p.height / 2, zoom: 1 };
}

/** Drag the picture by (dx, dy) pixels of a view that shows the square `view` pixels wide. */
export function panBy(crop: Crop, p: PictureSize, dx: number, dy: number, view: number): Crop {
	const scale = edge(crop, p) / view;
	return clampCrop({ ...crop, x: crop.x - dx * scale, y: crop.y - dy * scale }, p);
}

/**
 * Zoom to `zoom`, keeping the point of the picture under `at` where it is. `at` is a position
 * in the view from 0 to 1 (default: its centre).
 */
export function zoomTo(crop: Crop, p: PictureSize, zoom: number, at = { x: 0.5, y: 0.5 }): Crop {
	const next = clamp(zoom, 1, maxZoom(p));
	const before = edge(crop, p);
	const after = Math.min(p.width, p.height) / next;
	// The point under `at` in pixels of the picture stays: centre + (at − ½) · edge.
	return clampCrop(
		{
			zoom: next,
			x: crop.x + (at.x - 0.5) * (before - after),
			y: crop.y + (at.y - 0.5) * (before - after)
		},
		p
	);
}

/** The chosen square as a rectangle of the picture. */
export function sourceRect(crop: Crop, p: PictureSize): { x: number; y: number; size: number } {
	const c = clampCrop(crop, p);
	const size = edge(c, p);
	return { x: c.x - size / 2, y: c.y - size / 2, size };
}

/** Where to put an <img> of the whole picture so that a view of `view` pixels shows the square. */
export function placement(
	crop: Crop,
	p: PictureSize,
	view: number
): { width: number; height: number; left: number; top: number } {
	const r = sourceRect(crop, p);
	const scale = view / r.size;
	return {
		width: p.width * scale,
		height: p.height * scale,
		left: -r.x * scale,
		top: -r.y * scale
	};
}

/** `placement` as an inline style. */
export function placementStyle(crop: Crop, p: PictureSize, view: number): string {
	const { width, height, left, top } = placement(crop, p, view);
	const px = (v: number) => `${Math.round(v * 100) / 100}px`;
	return `width:${px(width)};height:${px(height)};transform:translate3d(${px(left)},${px(top)},0)`;
}
