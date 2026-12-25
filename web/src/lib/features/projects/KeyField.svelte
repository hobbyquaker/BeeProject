<script lang="ts">
	import { Input } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import type { KeyDraft } from './key-draft.svelte';

	let { draft }: { draft: KeyDraft } = $props();
</script>

<Input
	label={core('project.new.key')}
	value={draft.value}
	oninput={(e) => (e.currentTarget.value = draft.type(e.currentTarget.value))}
	onblur={() => draft.leave()}
	hint={core('project.new.keyHint', { key: draft.value || 'KEY' })}
	error={draft.error}
	maxlength={6}
	autocomplete="off"
	spellcheck={false}
	inputClass="font-mono uppercase tracking-wide sm:max-w-32"
/>
