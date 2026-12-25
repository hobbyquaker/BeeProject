/**
 * The colours of projects: a palette of quiet pastels, stored as a key. What a key looks like in
 * the light and the dark theme is in `app.css`: `data-project-color="sage"` on an element gives it
 * and everything in it the utilities `bg-project-fill` with `text-project-ink` on it (areas: tile,
 * chip) and `bg-project` / `text-project` (small marks: dot, tab, a line).
 */
import { defineMessages } from '$lib/i18n/index.svelte';

/** In the order of the picker. The server accepts the same keys (internal/api/projects.go). */
export const PROJECT_COLORS = [
	'rose',
	'peach',
	'vanilla',
	'pistachio',
	'sage',
	'lagoon',
	'sky',
	'lavender',
	'lilac',
	'stone'
] as const;
export type ProjectColor = (typeof PROJECT_COLORS)[number];

/** For projects without a choice: one after another they differ clearly. */
const BY_ID: readonly ProjectColor[] = [
	'sky',
	'peach',
	'sage',
	'lavender',
	'vanilla',
	'lagoon',
	'rose',
	'pistachio',
	'lilac'
];

/** The colour a project has: the chosen one, otherwise one that follows from its id. */
export function projectColor(project: { id: number; color?: string | null }): ProjectColor {
	const chosen = PROJECT_COLORS.find((c) => c === project.color);
	return chosen ?? BY_ID[Math.abs(Math.trunc(project.id)) % BY_ID.length];
}

/** The names of the colours: `colorName('sage')`. */
export const colorName = defineMessages({
	en: {
		rose: 'Rose',
		peach: 'Peach',
		vanilla: 'Vanilla',
		pistachio: 'Pistachio',
		sage: 'Sage',
		lagoon: 'Lagoon',
		sky: 'Sky',
		lavender: 'Lavender',
		lilac: 'Lilac',
		stone: 'Stone'
	},
	de: {
		rose: 'Rosé',
		peach: 'Pfirsich',
		vanilla: 'Vanille',
		pistachio: 'Pistazie',
		sage: 'Salbei',
		lagoon: 'Lagune',
		sky: 'Himmel',
		lavender: 'Lavendel',
		lilac: 'Flieder',
		stone: 'Kiesel'
	}
});
