<script lang="ts">
	/** "Add item": a quiet row that turns into the form and stays open for the next one. */
	import { Plus } from '@lucide/svelte';
	import { tick } from 'svelte';
	import type { Id } from '$lib/api';
	import ItemForm from './ItemForm.svelte';
	import { createData } from './logic';
	import { t } from './messages';
	import type { ProjectShopping, TaskShopping } from './store.svelte';

	interface Props {
		taskId: Id;
		shop: TaskShopping | ProjectShopping;
		currency: string;
		open?: boolean;
	}
	let { taskId, shop, currency, open = $bindable(false) }: Props = $props();
	let button = $state<HTMLButtonElement | null>(null);
</script>

{#if open}
	<div class="bg-sunken/60 px-3 py-3.5 sm:px-4">
		<ItemForm
			{currency}
			onsave={async (d) => {
				await shop.add(taskId, createData(d));
			}}
			oncancel={async () => {
				open = false;
				await tick();
				button?.focus();
			}}
		/>
	</div>
{:else}
	<button
		bind:this={button}
		type="button"
		class="flex w-full items-center gap-2.5 px-3 py-2.5 text-left text-muted transition-colors hover:bg-hover hover:text-fg sm:px-4 touch:min-h-11"
		onclick={() => (open = true)}
	>
		<Plus size={16} aria-hidden="true" />
		{t('form.add')}
	</button>
{/if}
