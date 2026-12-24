<script lang="ts">
	import { t } from '$lib/i18n/index.svelte';
	import Dialog from './Dialog.svelte';
	import FormActions from './FormActions.svelte';
	import { confirmState } from './confirm.svelte';

	const c = $derived(confirmState.current);
	// Keep the last question while the dialog animates out.
	let shown = $state(confirmState.current);
	$effect(() => {
		if (c) shown = c;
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
	<div class="-mt-5"></div>
	{#snippet footer()}
		<FormActions
			submit={shown?.confirmLabel ?? t('common.confirm')}
			cancel={shown?.cancelLabel}
			danger={shown?.danger}
			autofocus
			onsubmit={() => confirmState.answer(true)}
			oncancel={() => confirmState.answer(false)}
		/>
	{/snippet}
</Dialog>
