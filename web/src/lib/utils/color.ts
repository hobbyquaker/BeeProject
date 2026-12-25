/** Colours derived from data: avatar backgrounds, label tints. Projects: projectColor.ts. */

/** Hues that sit well next to honey amber and read with white text in both themes. */
const HUES = [18, 42, 105, 150, 178, 205, 232, 262, 292, 328, 352];

/** A stable, pleasant colour for an id (users, the subtasks of one task). */
export function colorForId(id: number): string {
	const hue = HUES[Math.abs(Math.trunc(id)) % HUES.length];
	return `oklch(0.58 0.125 ${hue})`;
}

/** Up to two initials of a name: "Ada Lovelace" → "AL", "maja" → "M". */
export function initials(name: string): string {
	const parts = name
		.trim()
		.split(/[\s._@-]+/)
		.filter(Boolean);
	if (parts.length === 0) return '?';
	const first = [...parts[0]][0] ?? '';
	const last = parts.length > 1 ? ([...parts[parts.length - 1]][0] ?? '') : '';
	return (first + last).toUpperCase();
}

/**
 * Inline style for a chip in a custom colour (labels, statuses): a soft tint of the colour as
 * background and a text colour pulled towards the foreground, readable in both themes.
 */
export function tintStyle(color: string): string {
	return (
		`background-color: color-mix(in oklch, ${color} 16%, transparent);` +
		`color: color-mix(in oklch, ${color} 55%, var(--fg));` +
		`border-color: color-mix(in oklch, ${color} 30%, transparent);`
	);
}

/** Colours offered when a status or label is created. */
export const SWATCHES: readonly string[] = [
	'#9a8f85',
	'#ef4444',
	'#f97316',
	'#ffb61e',
	'#84cc16',
	'#2e9e62',
	'#14b8a6',
	'#0ea5e9',
	'#3b82f6',
	'#8b5cf6',
	'#d946ef',
	'#ec4899'
];
