import { describe, expect, it } from 'vitest';
import { fit } from './paper';

describe('a table on paper', () => {
	it('stays as it is when it fits', () => {
		expect(fit(400)).toEqual({ scale: 1, landscape: false, breaks: false });
	});
	it('gets smaller type first', () => {
		const got = fit(800);
		expect(got).toMatchObject({ landscape: false, breaks: false });
		expect(got.scale * 800).toBeLessThanOrEqual(((210 - 36) * 96) / 25.4);
	});
	it('then a sheet in landscape', () => {
		const got = fit(1100);
		expect(got).toMatchObject({ landscape: true, breaks: false });
		expect(got.scale * 1100).toBeLessThanOrEqual(((297 - 36) * 96) / 25.4);
	});
	it('stays upright inside a list', () => {
		expect(fit(1100, true)).toMatchObject({ landscape: false, breaks: true });
	});
	it('and breaks words only when that is not enough', () => {
		expect(fit(3000)).toMatchObject({ landscape: true, breaks: true });
	});
});
