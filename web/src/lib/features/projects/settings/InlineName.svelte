<script lang="ts">
	/**
	 * A name that is edited in place: Enter or leaving the field saves, Escape puts it back.
	 * `save` may throw; the old name then returns and the parent shows the reason.
	 */
	import { Input } from '$lib/components/ui';
	import { t } from '../messages';

	interface Props {
		value: string;
		label: string;
		disabled?: boolean;
		/** A sentence if the name cannot be used. */
		check?: (name: string) => string | null;
		save: (name: string) => Promise<void>;
		class?: string;
	}
	let { value, label, disabled = false, check, save, class: className = '' }: Props = $props();

	/** `null` while not edited, so changes by others show up. */
	let draft = $state<string | null>(null);
	let input = $state<HTMLInputElement | null>(null);

	const error = $derived.by(() => {
		if (draft === null || draft.trim() === value) return null;
		if (!draft.trim()) return t('nameRequired');
		return check?.(draft.trim()) ?? null;
	});

	async function commit() {
		const name = draft?.trim();
		// An unusable name stays in the field with its message until it is fixed or escaped.
		if (name === undefined || error) return;
		draft = null;
		if (name !== value) await save(name);
	}
</script>

<Input
	bind:ref={input}
	bind:value={() => draft ?? value, (v) => (draft = String(v ?? ''))}
	aria-label={label}
	{disabled}
	{error}
	maxlength={50}
	autocomplete="off"
	class={className}
	onblur={commit}
	onkeydown={(e) => {
		if (e.key === 'Enter') {
			e.preventDefault();
			if (!error) input?.blur();
		} else if (e.key === 'Escape' && draft !== null) {
			e.stopPropagation();
			draft = null;
		}
	}}
/>
