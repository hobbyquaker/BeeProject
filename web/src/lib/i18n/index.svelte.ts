/**
 * i18n (D-9): German and English, the browser's language by default, the choice persisted.
 *
 * Shared strings live in `en.ts` / `de.ts` and are read with `t('common.save')`.
 * A feature keeps its own strings next to its code, so features never edit a shared dictionary:
 *
 *   const t = defineMessages({
 *     en: { 'board.empty': 'Nothing here yet', 'board.count': { one: '{count} task', other: '{count} tasks' } },
 *     de: { 'board.empty': 'Noch nichts da',   'board.count': { one: '{count} Aufgabe', other: '{count} Aufgaben' } }
 *   });
 *   t('board.count', { count: 3 })
 *
 * A key missing in one language is a type error. Calls are reactive: the text changes
 * when the language is switched.
 */
import { de } from './de';
import { en } from './en';

export type Locale = 'en' | 'de';
export const LOCALES: readonly Locale[] = ['en', 'de'];
export const LOCALE_NAMES: Record<Locale, string> = { en: 'English', de: 'Deutsch' };

const STORAGE_KEY = 'bee.locale';

/** A plural message picks its form from `params.count`. */
export type Plural = { zero?: string; one: string; other: string };
export type Message = string | Plural;
export type Params = Record<string, string | number | null | undefined>;

function detect(): Locale {
	if (typeof localStorage !== 'undefined') {
		try {
			const saved = localStorage.getItem(STORAGE_KEY);
			if (saved === 'en' || saved === 'de') return saved;
		} catch {
			// storage blocked: fall through to the browser language
		}
	}
	if (typeof navigator !== 'undefined') {
		for (const lang of navigator.languages ?? [navigator.language]) {
			const short = lang?.slice(0, 2).toLowerCase();
			if (short === 'de' || short === 'en') return short;
		}
	}
	return 'en';
}

/** The language was picked here once, not taken from the browser. */
function stored(): boolean {
	try {
		return localStorage.getItem(STORAGE_KEY) !== null;
	} catch {
		return false;
	}
}

const initial = detect();
let locale = $state<Locale>(initial);

export const i18n = {
	get locale(): Locale {
		return locale;
	},
	/** The BCP 47 tag for `Intl` formatters. */
	get tag(): string {
		return locale === 'de' ? 'de-DE' : 'en-GB';
	},
	get chosen(): boolean {
		return stored();
	},
	set(next: Locale) {
		locale = next;
		try {
			localStorage.setItem(STORAGE_KEY, next);
		} catch {
			// not persisted, still switched
		}
		if (typeof document !== 'undefined') document.documentElement.lang = next;
	}
};

if (typeof document !== 'undefined') document.documentElement.lang = initial;

const pluralRules: Partial<Record<Locale, Intl.PluralRules>> = {};

export function format(message: Message, params: Params | undefined, loc: Locale): string {
	let text: string;
	if (typeof message === 'string') {
		text = message;
	} else {
		const count = Number(params?.count ?? 0);
		if (count === 0 && message.zero !== undefined) text = message.zero;
		else {
			const rules = (pluralRules[loc] ??= new Intl.PluralRules(loc));
			text = rules.select(count) === 'one' ? message.one : message.other;
		}
	}
	if (!params) return text;
	return text.replace(/\{(\w+)\}/g, (m, name: string) =>
		params[name] === undefined || params[name] === null ? m : String(params[name])
	);
}

/** Create a typed translate function over a feature's own dictionaries. */
export function defineMessages<E extends Record<string, Message>>(dicts: {
	en: E;
	de: Record<keyof E, Message>;
}): (key: keyof E & string, params?: Params) => string {
	return (key, params) => {
		const message = dicts[locale][key] ?? dicts.en[key];
		if (message === undefined) return key;
		return format(message, params, locale);
	};
}

/** The shared strings. */
export const t = defineMessages({ en, de });
export type CoreKey = keyof typeof en;

export * from './format';
