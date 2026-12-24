/**
 * The form behind the general settings. It lives in the settings page, so switching between the
 * tabs keeps what was typed, and it follows changes made elsewhere for untouched fields.
 */
import type { Project, ProjectUpdate } from '$lib/api';
import { changedFields, rebaseForm } from '../logic';

export interface GeneralValues {
	name: string;
	description: string;
	/** `YYYY-MM-DD` or empty. */
	target_date: string;
	currency: string;
}

export function valuesOf(p: Project): GeneralValues {
	return {
		name: p.name,
		description: p.description,
		target_date: p.target_date ?? '',
		currency: p.currency
	};
}

export class GeneralForm {
	base: GeneralValues;
	values: GeneralValues;

	constructor(p: Project) {
		this.base = $state.raw(valuesOf(p));
		this.values = $state(valuesOf(p));
	}

	get dirty(): boolean {
		return Object.keys(changedFields(this.values, this.base)).length > 0;
	}

	/** The server's current values. */
	sync(p: Project) {
		const next = valuesOf(p);
		this.values = rebaseForm(this.values, this.base, next);
		this.base = next;
	}

	discard() {
		this.values = { ...this.base };
	}

	/** Only what changed, as the PATCH body. */
	update(): ProjectUpdate {
		this.values.name = this.values.name.trim();
		const { target_date, ...rest } = changedFields(this.values, this.base);
		return target_date === undefined ? rest : { ...rest, target_date: target_date || null };
	}
}
