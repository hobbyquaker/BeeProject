<script lang="ts">
	import { t } from '$lib/i18n/index.svelte';
	import Checkbox from './Checkbox.svelte';
	import Dialog from './Dialog.svelte';
	import FormActions from './FormActions.svelte';
	import { confirmState } from './confirm.svelte';

	const c = $derived(confirmState.current);
	// Keep the last question while the dialog animates out.
	let shown = $state(confirmState.current);
	let ticked = $state(false);
	$effect(() => {
		if (!c) return;
		shown = c;
		ticked = false;
	});
</script>

<Dialog
	open={c !== null}
	title={shown?.title ?? t('confirm.title')}
	description={shown?.body}
	size="sm"
	onTop
	onclose={() => confirmState.answer(false)}
>
	{#if shown?.option}
		<Checkbox bind:checked={ticked} label={shown.option} />
	{:else}
		<div class="-mt-5"></div>
	{/if}
	{#snippet footer()}
		<FormActions
			submit={shown?.confirmLabel ?? t('common.confirm')}
			cancel={shown?.cancelLabel}
			danger={shown?.danger}
			autofocus
			onsubmit={() => confirmState.answer(true, ticked)}
			oncancel={() => confirmState.answer(false, ticked)}
		/>
	{/snippet}
</Dialog>
