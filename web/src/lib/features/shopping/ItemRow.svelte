<script lang="ts">
	/**
	 * One thing to buy: tick it off (bought), mark it as ordered, open it at the shop, and edit it in
	 * place by clicking its name. Used by the task's list and by the overview.
	 */
	import { Check, Circle, Pencil, Trash2, Truck } from '@lucide/svelte';
	import { tick, type Snippet } from 'svelte';
	import type { ShoppingItem, TaskSummary } from '$lib/api';
	import { Badge, Button, Checkbox, IconButton, TaskRef, toast } from '$lib/components/ui';
	import { formatMoney, t as core } from '$lib/i18n/index.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import ItemForm from './ItemForm.svelte';
	import ItemNote from './ItemNote.svelte';
	import { changes, draftOf, type Draft } from './logic';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';
	import { attempt, type ProjectShopping, type TaskShopping } from './store.svelte';
	import VendorChip from './VendorChip.svelte';

	interface Props {
		item: ShoppingItem;
		shop: TaskShopping | ProjectShopping;
		currency: string;
		canEdit: boolean;
		/** Show which task it is for (the list by shop). */
		task?: TaskSummary;
		/** Mark it as not needed yet (the list by shop). */
		later?: boolean;
		/** Called before a change, so a filtered list can keep showing the item. */
		onchange?: (item: ShoppingItem) => void;
		/** The drag handle. */
		handle?: Snippet;
		/** For the row, not for the form. */
		class?: string;
	}
	let {
		item,
		shop,
		currency,
		canEdit,
		task,
		later = false,
		onchange,
		handle,
		class: className = ''
	}: Props = $props();

	let editing = $state<'name' | 'price' | null>(null);
	let nameButton = $state<HTMLButtonElement | null>(null);

	const bought = $derived(item.state === 'bought');
	const ordered = $derived(item.state === 'ordered');

	function setState(state: ShoppingItem['state']) {
		onchange?.(item);
		void attempt(shop.setState(item, state));
	}

	async function close() {
		editing = null;
		await tick();
		nameButton?.focus();
	}

	async function save(draft: Draft) {
		onchange?.(item);
		await shop.update(item, changes(item, draft));
		await close();
	}

	async function remove() {
		const { name } = item;
		try {
			const undo = await shop.remove(item);
			toast.info(t('item.removed', { name }), {
				action: { label: core('common.undo'), run: () => void attempt(undo()) }
			});
		} catch (e) {
			toast.error(e);
		}
	}
</script>

{#if editing}
	<div class="bg-sunken/60 px-3 py-3.5 sm:px-4">
		<ItemForm
			initial={draftOf(item)}
			{currency}
			focus={editing}
			onsave={save}
			oncancel={() => void close()}
		>
			{#snippet extra()}
				<Button variant="ghost" size="sm" icon={Trash2} onclick={remove}>
					{core('common.remove')}
				</Button>
			{/snippet}
		</ItemForm>
	</div>
{:else}
	<div class="group/item flex items-start gap-2.5 px-3 py-2.5 sm:px-4 {className}">
		{@render handle?.()}
		{#if canEdit}
			<Checkbox
				checked={bought}
				aria-label={t('item.bought', { name: item.name })}
				onchange={(on) => setState(on ? 'bought' : 'open')}
				class="touch:pt-0.5"
			/>
		{:else}
			<span class="flex h-5 w-4 shrink-0 items-center">
				{#if bought}
					<Check size={16} class="text-success-text" aria-label={core('shoppingState.bought')} />
				{:else if ordered}
					<Truck size={16} class="text-info-text" aria-hidden="true" />
				{:else}
					<Circle size={14} class="text-subtle" aria-label={core('shoppingState.open')} />
				{/if}
			</span>
		{/if}

		<div class="min-w-0 flex-1">
			{#if canEdit}
				<button
					bind:this={nameButton}
					type="button"
					class="block max-w-full rounded-xs text-left leading-5 font-medium [overflow-wrap:anywhere] transition-colors hover:text-accent-text
					{bought ? 'text-subtle' : 'text-fg'}"
					title={t('item.edit', { name: item.name })}
					onclick={() => (editing = 'name')}
				>
					<span class={bought ? 'line-through' : ''}>{item.name}</span>
					<Pencil
						size={12}
						class="ml-1 inline align-baseline text-subtle opacity-0 transition-opacity group-hover/item:opacity-100 touch:hidden"
						aria-hidden="true"
					/>
				</button>
			{:else}
				<p
					class="leading-5 font-medium [overflow-wrap:anywhere] {bought
						? 'text-subtle line-through'
						: 'text-fg'}"
				>
					{item.name}
				</p>
			{/if}
			{#if item.vendor || item.url || ordered || task || later || item.quantity > 1}
				<div class="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted">
					{#if item.url || !task}<VendorChip vendor={item.vendor} url={item.url} />{/if}
					{#if item.quantity > 1}
						<span class="whitespace-nowrap tabular">
							{item.unit_price_cents === null
								? t('item.quantity', { count: item.quantity })
								: `${item.quantity} × ${formatMoney(item.unit_price_cents, currency)}`}
						</span>
					{/if}
					{#if ordered}<Badge tone="info" size="sm">{core('shoppingState.ordered')}</Badge>{/if}
					{#if task}
						<a
							href={taskPanel.href(task.ref)}
							class="flex min-w-0 items-center gap-1.5 hover:text-accent-text"
						>
							<TaskRef ref={task.ref} />
							<span class="min-w-0"><TaskTitle {task} parentClass="" /></span>
						</a>
					{/if}
					{#if later}<Badge size="sm">{t('item.later')}</Badge>{/if}
				</div>
			{/if}
			{#if item.note}<div class="mt-1"><ItemNote note={item.note} /></div>{/if}
		</div>

		<div class="min-w-16 text-right leading-5 whitespace-nowrap tabular">
			{#if item.total_cents !== null}
				<span class="font-medium {bought ? 'text-subtle' : 'text-fg'}">
					{formatMoney(item.total_cents, currency)}
				</span>
			{:else if canEdit && !bought}
				<button
					type="button"
					class="relative rounded-xs text-[0.8125rem] text-accent-text underline decoration-dotted underline-offset-4 before:absolute before:-inset-2 hover:decoration-solid"
					aria-label={t('item.addPriceFor', { name: item.name })}
					onclick={() => (editing = 'price')}
				>
					{t('item.addPrice')}
				</button>
			{:else}
				<span class="text-subtle">–</span>
			{/if}
		</div>

		{#if canEdit}
			<div class="-my-1 w-7 touch:-my-2.5 touch:w-10">
				{#if !bought}
					<IconButton
						icon={Truck}
						size="sm"
						label={ordered ? t('item.unorder') : t('item.order')}
						aria-pressed={ordered}
						class={ordered
							? '!rounded-full !bg-info-soft !text-info-text'
							: '!text-subtle hover:!text-fg'}
						onclick={() => setState(ordered ? 'open' : 'ordered')}
					/>
				{/if}
			</div>
		{/if}
	</div>
{/if}
