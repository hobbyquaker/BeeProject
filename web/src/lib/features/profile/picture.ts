/**
 * Opening a picture file in the browser and cutting the chosen square out of it.
 *
 * The browser decodes the file (so whatever it can show can be used, a HEIC photo in Safari
 * included) and turns it upright by its EXIF orientation; what is uploaded is a fresh JPEG of
 * the square, without any metadata of the original.
 */
import { sourceRect, type Crop, type PictureSize } from './crop';

export interface Picture extends PictureSize {
	/** The decoded original, upright. */
	image: HTMLImageElement;
	/** What the cropper shows: the original, or a smaller copy of a large photo. */
	displayUrl: string;
	/** Frees the object URLs. */
	release: () => void;
}

/** The edge of the uploaded square; the server scales it down once more. */
export const UPLOAD_EDGE = 768;
/** Photos with more pixels are shown through a smaller copy, so dragging stays smooth on a phone. */
const DISPLAY_MAX_PIXELS = 2_500_000;

export class UnreadablePictureError extends Error {
	constructor() {
		super('unreadable picture');
		this.name = 'UnreadablePictureError';
	}
}

/** The first picture file of a drop or paste, if any. */
export function pictureFrom(data: DataTransfer | null | undefined): File | null {
	for (const file of data?.files ?? []) if (file.type.startsWith('image/')) return file;
	for (const item of data?.items ?? []) {
		if (item.kind !== 'file' || !item.type.startsWith('image/')) continue;
		const file = item.getAsFile();
		if (file) return file;
	}
	return null;
}

function decode(url: string): Promise<HTMLImageElement> {
	return new Promise((resolve, reject) => {
		const image = new Image();
		image.decoding = 'async';
		image.onload = () =>
			image.naturalWidth > 0 && image.naturalHeight > 0
				? resolve(image)
				: reject(new UnreadablePictureError());
		image.onerror = () => reject(new UnreadablePictureError());
		image.src = url;
	});
}

function toBlob(canvas: HTMLCanvasElement, quality: number): Promise<Blob> {
	return new Promise((resolve, reject) =>
		canvas.toBlob(
			(blob) => (blob ? resolve(blob) : reject(new UnreadablePictureError())),
			'image/jpeg',
			quality
		)
	);
}

function draw(
	image: HTMLImageElement,
	source: { x: number; y: number; width: number; height: number },
	width: number,
	height: number
): HTMLCanvasElement {
	const canvas = document.createElement('canvas');
	canvas.width = width;
	canvas.height = height;
	const ctx = canvas.getContext('2d');
	if (!ctx) throw new UnreadablePictureError();
	// Transparent areas become white, as on the server.
	ctx.fillStyle = '#fff';
	ctx.fillRect(0, 0, width, height);
	ctx.imageSmoothingEnabled = true;
	ctx.imageSmoothingQuality = 'high';
	ctx.drawImage(image, source.x, source.y, source.width, source.height, 0, 0, width, height);
	return canvas;
}

/** Decode a file. Rejects with `UnreadablePictureError` when the browser cannot show it. */
export async function loadPicture(file: Blob): Promise<Picture> {
	const url = URL.createObjectURL(file);
	let image: HTMLImageElement;
	try {
		image = await decode(url);
	} catch (e) {
		URL.revokeObjectURL(url);
		throw e;
	}
	const width = image.naturalWidth;
	const height = image.naturalHeight;
	let displayUrl = url;
	if (width * height > DISPLAY_MAX_PIXELS) {
		try {
			const f = Math.sqrt(DISPLAY_MAX_PIXELS / (width * height));
			const small = draw(
				image,
				{ x: 0, y: 0, width, height },
				Math.round(width * f),
				Math.round(height * f)
			);
			displayUrl = URL.createObjectURL(await toBlob(small, 0.85));
		} catch {
			displayUrl = url; // the original works too, only slower
		}
	}
	return {
		image,
		width,
		height,
		displayUrl,
		release: () => {
			URL.revokeObjectURL(url);
			if (displayUrl !== url) URL.revokeObjectURL(displayUrl);
		}
	};
}

/** The chosen square as a JPEG, at most `UPLOAD_EDGE` pixels wide. */
export function renderCrop(picture: Picture, crop: Crop): Promise<Blob> {
	const r = sourceRect(crop, picture);
	const size = Math.max(1, Math.min(UPLOAD_EDGE, Math.round(r.size)));
	return toBlob(
		draw(picture.image, { x: r.x, y: r.y, width: r.size, height: r.size }, size, size),
		0.95
	);
}
