/** What is being typed into a date field, and what it means so far. Used by DateField and DatePanel. */
import { formatDate, i18n, t, today } from '$lib/i18n/index.svelte';
import { readDate, writeDate, type DateProblem, type DateReading } from './date-input';

export interface DateLimits {
	min?: string | null;
	max?: string | null;
	/** Which year is meant when none is typed: the next such day, or the last one. */
	prefer?: 'future' | 'past';
}

export class DateDraft {
	/** The text while it differs from the value, `null` otherwise. */
	text = $state<string | null>(null);
	problem = $state<DateProblem | null>(null);

	constructor(private limits: () => DateLimits) {}

	readonly reading: DateReading | null = $derived.by(() =>
		this.text === null
			? null
			: readDate(this.text, { locale: i18n.locale, today: today(), ...this.limits() })
	);
	/** The day the text means, once it means one. */
	readonly date = $derived(this.reading?.date || null);

	get message(): string | null {
		const { min, max } = this.limits();
		if (this.problem === 'min') return t('date.min', { date: formatDate(min!, 'medium') });
		if (this.problem === 'max') return t('date.max', { date: formatDate(max!, 'medium') });
		return this.problem && t(`date.${this.problem}`);
	}
	shown(value: string | null | undefined): string {
		return this.text ?? writeDate(value, i18n.locale);
	}
	type(text: string) {
		this.text = text;
		this.problem = null;
	}
	/** Take the text: the day, `''` for none, or `null` when it stays because it was not understood. */
	take(): string | null {
		const read = this.reading;
		if (!read) return null;
		if (read.problem) {
			this.problem = read.problem;
			return null;
		}
		this.reset();
		return read.date;
	}
	reset() {
		this.text = null;
		this.problem = null;
	}
}
