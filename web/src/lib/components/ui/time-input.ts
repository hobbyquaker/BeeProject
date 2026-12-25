/**
 * Reads a time of day as people type it: "14:30", "14.30", "14", "1430", "14 Uhr", "2 pm".
 * `''` for nothing, `null` for something that is no time of day.
 */
export function readTime(text: string): string | null {
	const s = text
		.toLowerCase()
		.replace(/\s*(uhr|h)\s*(?=\d|$)/, ':')
		.replace(/:$/, '')
		.trim();
	if (!s) return text.trim() ? null : '';
	const m = /^(\d{1,2})(?:\s?[:. ]?\s?(\d{2}))?\s*([ap])?(?:\.?m\.?)?$/.exec(s);
	if (!m) return null;
	let hour = Number(m[1]);
	const minute = Number(m[2] ?? 0);
	if (m[3]) {
		if (hour < 1 || hour > 12) return null;
		hour = (hour % 12) + (m[3] === 'p' ? 12 : 0);
	}
	if (hour > 23 || minute > 59) return null;
	const p = (n: number) => String(n).padStart(2, '0');
	return `${p(hour)}:${p(minute)}`;
}
