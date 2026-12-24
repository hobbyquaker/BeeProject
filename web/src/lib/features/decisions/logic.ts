/** Pure helpers of the decisions feature. No markup, no requests. */
import type { Decision, DecisionOption, Id, ProjectDecision } from '$lib/api';
import { isSafeUrl } from '$lib/features/markdown/render';

/** The API's limits (docs/api.md, task 21). */
export const MAX_OPTIONS = 50;
export const MAX_TITLE = 300;
/** The largest amount of a money field (`maxCents` in the API). */
export const MAX_CENTS = 100_000_000_000;

export interface Cover {
	src: string;
	alt: string;
}

const FENCE = /^\s{0,3}(```|~~~)/;
const PICTURE = /^\s{0,3}!\[((?:\\.|[^\]\\])*)\]\(([^\s()<>]+)(?:\s+"[^"]*")?\)\s*$/;

/**
 * Take the first picture that stands on a line of its own out of a description: an option shows
 * it large at the top of its card, so options with photos compare at a glance.
 */
export function splitCover(source: string | null | undefined): {
	cover: Cover | null;
	body: string;
} {
	const text = source ?? '';
	const lines = text.split('\n');
	let fence: string | null = null;
	for (let i = 0; i < lines.length; i++) {
		const mark = FENCE.exec(lines[i])?.[1];
		if (mark) {
			if (!fence) fence = mark;
			else if (fence === mark) fence = null;
			continue;
		}
		if (fence) continue;
		const m = PICTURE.exec(lines[i]);
		if (!m || !isSafeUrl(m[2])) continue;
		const rest = [...lines.slice(0, i), ...lines.slice(i + 1)].join('\n');
		return {
			cover: { src: m[2], alt: m[1].replace(/\\(.)/g, '$1') },
			body: rest.replace(/\n{3,}/g, '\n\n').trim()
		};
	}
	return { cover: null, body: text.trim() };
}

export function chosenOption(d: Decision): DecisionOption | undefined {
	return d.options.find((o) => o.id === d.chosen_option_id);
}

/** Open ones first, each group in the order they were asked (as the API lists them). */
export function sortDecisions(list: readonly Decision[]): Decision[] {
	const rank = (d: Decision) => (d.state === 'open' ? 0 : 1);
	return [...list].sort((a, b) => rank(a) - rank(b) || a.id - b.id);
}

/** The option a number key stands for: 1 is the first, 0 the tenth. */
export function optionIndexForKey(key: string): number | null {
	return /^[0-9]$/.test(key) ? (Number(key) + 9) % 10 : null;
}

/** The key that picks the option at this place, if there is one. */
export function keyForOption(index: number): string | null {
	return index < 10 ? String((index + 1) % 10) : null;
}

export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
	const out = [...list];
	const [item] = out.splice(from, 1);
	if (item !== undefined) out.splice(Math.max(0, Math.min(out.length, to)), 0, item);
	return out;
}

/** What a text field sends: trimmed, and `null` for nothing. */
export function textOrNull(value: string): string | null {
	return value.trim() || null;
}

/** `?review` starts with the first open decision, `?review=12` with that one. */
export function parseReview(param: string | null): { on: boolean; startId: Id | null } {
	if (param === null) return { on: false, startId: null };
	return { on: true, startId: /^[1-9]\d*$/.test(param) ? Number(param) : null };
}

export const isOpen = (e: ProjectDecision): boolean => e.decision.state === 'open';

// ---- Prices ---------------------------------------------------------------------------------

export interface PriceMark {
	/** The lowest price, where at least two options have one and they differ. */
	cheapest: boolean;
	/** How much more than the cheapest, in cents; `null` for the cheapest and without a comparison. */
	more: number | null;
	/** Some option of the decision has a price, so one without it says so. */
	compared: boolean;
}

const NO_MARK: PriceMark = { cheapest: false, more: null, compared: false };

/**
 * How the prices of a decision's options compare, by option id. An option without a price takes
 * no part: it is not free, its price is just not known.
 */
export function priceMarks(
	options: readonly Pick<DecisionOption, 'id' | 'price_cents'>[]
): Map<Id, PriceMark> {
	const prices = options.map((o) => o.price_cents).filter((p) => p !== null);
	const min = prices.length >= 2 ? Math.min(...prices) : null;
	const differ = min !== null && prices.some((p) => p > min);
	const compared = prices.length > 0;
	return new Map(
		options.map((o) => {
			const p = o.price_cents;
			if (p === null || min === null || !differ) return [o.id, { ...NO_MARK, compared }];
			return [o.id, { cheapest: p === min, more: p > min ? p - min : null, compared }];
		})
	);
}

export function priceMark(
	option: Pick<DecisionOption, 'id'>,
	among: readonly Pick<DecisionOption, 'id' | 'price_cents'>[] | undefined
): PriceMark {
	return (among && priceMarks(among).get(option.id)) || NO_MARK;
}

export type PriceInput =
	{ ok: true; cents: number | null } | { ok: false; error: 'invalid' | 'tooHigh' };

/**
 * Read a price field with the app's money parser (pass `parseMoney`): empty is "no price".
 * Anything that is no plain amount is an error and never a guess: "2x 1200" is not 21200.
 * The currency's code or "Euro" may stand beside the number.
 */
export function readPrice(
	text: string,
	parse: (s: string) => number | null,
	currency = 'EUR'
): PriceInput {
	if (!text.trim()) return { ok: true, cents: null };
	const plain = text.replace(new RegExp(`euros?|${currency}`, 'gi'), '');
	const cents = /[\p{L}]/u.test(plain) ? null : parse(plain);
	if (cents === null || cents < 0) return { ok: false, error: 'invalid' };
	if (cents > MAX_CENTS) return { ok: false, error: 'tooHigh' };
	return { ok: true, cents };
}

/** Cents for an input field, in the language's notation without grouping: "2400,00". */
export function priceText(cents: number | null | undefined, locale: string): string {
	if (cents === null || cents === undefined) return '';
	return (cents / 100).toLocaleString(locale, {
		minimumFractionDigits: 2,
		maximumFractionDigits: 2,
		useGrouping: false
	});
}
