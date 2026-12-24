import { render, screen } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '$lib/api';
import { Avatar } from '$lib/components/ui';
import { createMock } from '$lib/dev/mock';
import { people } from '$lib/stores/people.svelte';
import { session } from '$lib/stores/session.svelte';
import {
	clampCrop,
	edge,
	initialCrop,
	maxZoom,
	MAX_ZOOM,
	panBy,
	placement,
	sourceRect,
	zoomTo
} from './crop';
import { pictureFrom } from './picture';

const portrait = { width: 3000, height: 4000 };
const landscape = { width: 4000, height: 3000 };

describe('crop geometry', () => {
	it('starts with the largest centred square', () => {
		expect(sourceRect(initialCrop(portrait), portrait)).toEqual({ x: 0, y: 500, size: 3000 });
		expect(sourceRect(initialCrop(landscape), landscape)).toEqual({ x: 500, y: 0, size: 3000 });
	});

	it('never leaves the picture', () => {
		for (const p of [portrait, landscape, { width: 500, height: 500 }]) {
			for (const crop of [
				{ x: -900, y: -900, zoom: 1 },
				{ x: 1e6, y: 1e6, zoom: 3 },
				{ x: 10, y: 3990, zoom: 99 },
				{ x: 100, y: 100, zoom: 0.1 }
			]) {
				const r = sourceRect(crop, p);
				expect(r.x).toBeGreaterThanOrEqual(0);
				expect(r.y).toBeGreaterThanOrEqual(0);
				expect(r.x + r.size).toBeLessThanOrEqual(p.width + 1e-9);
				expect(r.y + r.size).toBeLessThanOrEqual(p.height + 1e-9);
				expect(clampCrop(crop, p).zoom).toBeGreaterThanOrEqual(1);
				expect(clampCrop(crop, p).zoom).toBeLessThanOrEqual(MAX_ZOOM);
			}
		}
	});

	it('zooms no further than the picture has pixels for', () => {
		expect(maxZoom(portrait)).toBe(MAX_ZOOM);
		expect(maxZoom({ width: 192, height: 300 })).toBe(2);
		expect(maxZoom({ width: 40, height: 40 })).toBe(1);
	});

	it('drags the picture with the pointer, in pixels of the view', () => {
		// A portrait photo in a 300 px view: 10 px per view pixel. Dragging down shows what is above.
		const c = panBy(initialCrop(portrait), portrait, 0, 20, 300);
		expect(sourceRect(c, portrait)).toEqual({ x: 0, y: 300, size: 3000 });
		// Sideways there is nothing to move at zoom 1.
		expect(panBy(c, portrait, 500, 0, 300)).toEqual(c);
		// Zoomed in twice, a view pixel is half as many picture pixels.
		const z = zoomTo(initialCrop(portrait), portrait, 2);
		expect(panBy(z, portrait, -30, 0, 300).x - z.x).toBeCloseTo(150);
	});

	it('keeps the point under the cursor when zooming', () => {
		const start = panBy(initialCrop(landscape), landscape, -40, 0, 300);
		const at = { x: 0.8, y: 0.25 };
		const point = (c: typeof start) => {
			const r = sourceRect(c, landscape);
			return { x: r.x + at.x * r.size, y: r.y + at.y * r.size };
		};
		const zoomed = zoomTo(start, landscape, 2.5, at);
		expect(edge(zoomed, landscape)).toBeCloseTo(1200);
		expect(point(zoomed).x).toBeCloseTo(point(start).x);
		expect(point(zoomed).y).toBeCloseTo(point(start).y);
		// And back out it is pushed inside again rather than showing a border.
		expect(sourceRect(zoomTo(zoomed, landscape, 1, at), landscape).size).toBe(3000);
	});

	it('places the whole picture so that the view shows the square', () => {
		const c = zoomTo(initialCrop(portrait), portrait, 2);
		// The square is 1500 px, shown in 150 px: a tenth.
		expect(placement(c, portrait, 150)).toEqual({ width: 300, height: 400, left: -75, top: -125 });
	});
});

describe('pictureFrom', () => {
	const file = (name: string, type: string) => new File(['x'], name, { type });
	it('takes the first picture of a drop or paste and nothing else', () => {
		const photo = file('a.jpg', 'image/jpeg');
		expect(
			pictureFrom({ files: [file('a.pdf', 'application/pdf'), photo], items: [] } as never)
		).toBe(photo);
		expect(pictureFrom({ files: [file('a.txt', 'text/plain')], items: [] } as never)).toBeNull();
		expect(
			pictureFrom({
				files: [],
				items: [
					{ kind: 'string', type: 'text/plain', getAsFile: () => null },
					{ kind: 'file', type: 'image/png', getAsFile: () => photo }
				]
			} as never)
		).toBe(photo);
		expect(pictureFrom(null)).toBeNull();
	});
});

describe('a new picture shows everywhere', () => {
	beforeEach(() => {
		people.reset();
	});

	it('replaces the picture of copies of the user that were loaded before', async () => {
		const willi = { id: 2, name: 'Willi Wachs', avatar_url: null };
		render(Avatar, { user: willi });
		expect(screen.getByRole('img', { name: 'Willi Wachs' }).tagName).toBe('SPAN'); // initials

		people.apply({ id: 2, avatar_url: '/api/v1/avatars/abc' });
		await vi.waitFor(() =>
			expect(screen.getByRole('img', { name: 'Willi Wachs' })).toHaveAttribute(
				'src',
				'/api/v1/avatars/abc'
			)
		);
		// Removed again: back to initials, although the stale copy never changed.
		people.apply({ id: 2, avatar_url: null });
		await vi.waitFor(() =>
			expect(screen.getByRole('img', { name: 'Willi Wachs' }).tagName).toBe('SPAN')
		);
	});

	it('prefers what it heard over an older copy, and catches up after a reconnect', async () => {
		expect(people.avatarUrl({ id: 3, avatar_url: 'https://idp.example/f.png' })).toBe(
			'https://idp.example/f.png'
		);
		people.apply({ id: 3, avatar_url: '/api/v1/avatars/one' });
		expect(people.avatarUrl({ id: 3, avatar_url: 'https://idp.example/f.png' })).toBe(
			'/api/v1/avatars/one'
		);

		const mock = createMock();
		vi.stubGlobal('fetch', mock.fetch);
		mock.data.users[2].avatar_url = '/api/v1/avatars/two';
		await people.refresh();
		expect(people.avatarUrl({ id: 3, avatar_url: null })).toBe('/api/v1/avatars/two');
	});

	it('uploads and removes through the API, and tells the other sessions', async () => {
		const mock = createMock();
		vi.stubGlobal('fetch', mock.fetch);
		const events: [string, unknown][] = [];
		mock.subscribe((type, data) => events.push([type, data]));
		await session.load(true);

		const me = await api.avatar.upload(new Blob(['x'], { type: 'image/jpeg' }));
		expect(me.avatar_url).toBeTruthy();
		expect(api.avatar.isUploaded(me)).toBe(true);
		expect(events[0][0]).toBe('user.updated');
		expect((events[0][1] as { user: typeof me }).user).toEqual(me);
		session.update(me);
		expect(session.user?.avatar_url).toBe(me.avatar_url);

		const after = await api.avatar.remove();
		expect(after.avatar_url).toBeNull();
		expect(events).toHaveLength(2);
	});

	it('tells an uploaded picture from the one of the sign-in', () => {
		expect(api.avatar.isUploaded({ avatar_url: '/api/v1/avatars/abc' })).toBe(true);
		expect(api.avatar.isUploaded({ avatar_url: 'https://idp.example/me.png' })).toBe(false);
		expect(api.avatar.isUploaded({ avatar_url: null })).toBe(false);
	});
});
