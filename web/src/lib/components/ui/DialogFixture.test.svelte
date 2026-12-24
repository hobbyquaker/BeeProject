<script lang="ts">
	/** For pieces.test.ts. */
	import Dialog from './Dialog.svelte';
	import FormActions from './FormActions.svelte';
	import Input from './Input.svelte';

	let { onsubmit }: { onsubmit: () => void } = $props();
	let open = $state(true);
</script>

<Dialog bind:open title="New project">
	<form
		id="fixture"
		onsubmit={(e) => {
			e.preventDefault();
			onsubmit();
		}}
	>
		<Input label="Name" autofocus />
	</form>
	{#snippet footer()}
		<FormActions form="fixture" submit="Create" oncancel={() => (open = false)} />
		<div tabindex="-1" data-testid="end"></div>
	{/snippet}
</Dialog>
