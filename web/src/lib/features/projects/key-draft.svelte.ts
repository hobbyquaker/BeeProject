/**
 * The short key of a project that is being created: suggested until somebody types one, and refused
 * when it is in use. Shown by `KeyField`.
 */
import { t as core } from '$lib/i18n/index.svelte';
import { projects } from '$lib/stores/projects.svelte';
import { isValidProjectKey } from '$lib/utils/project';
import { overview } from './overview.svelte';

export class KeyDraft {
	#typed = $state<string | null>(null);
	/** Keys the server refused: projects of others, which this person cannot see. */
	#refused = $state<string[]>([]);
	#suggest: (taken: ReadonlySet<string>) => string;

	constructor(suggest: (taken: ReadonlySet<string>) => string) {
		this.#suggest = suggest;
	}

	readonly taken: ReadonlySet<string> = $derived(
		new Set([...projects.list, ...overview.archived].map((p) => p.key).concat(this.#refused))
	);
	readonly value: string = $derived.by(() => this.#typed ?? this.#suggest(this.taken));
	readonly error: string | null = $derived.by(() => {
		if (!this.value) return null;
		if (!isValidProjectKey(this.value)) return core('project.new.keyInvalid');
		return this.taken.has(this.value) ? core('project.new.keyTaken') : null;
	});
	readonly valid: boolean = $derived(this.value !== '' && !this.error);

	/** Returns what the field then shows. */
	type(text: string): string {
		return (this.#typed = text.toUpperCase().replace(/[^A-Z0-9]/g, ''));
	}
	/** Left empty: back to the suggestion. */
	leave() {
		if (!this.#typed) this.#typed = null;
	}
	/** The server says it is in use. It stays in the field, so the message has something to point at. */
	refuse(key: string) {
		this.#typed = key;
		this.#refused.push(key);
	}
	reset() {
		this.#typed = null;
		this.#refused = [];
	}
}
