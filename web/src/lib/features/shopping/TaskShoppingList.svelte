<script lang="ts">
	/**
	 * What has to be bought for a task: <TaskShoppingList taskId={task.id} />.
	 * Loads and refreshes itself; needs the task's project in `currentProject` (currency, role).
	 * Mounted by the task panel (task 13), whose section already has the title: `heading={false}`.
	 */
	import { ArrowRight, GripVertical } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { flip } from 'svelte/animate';
	import type { Id, ShoppingItem } from '$lib/api';
	import { projectHref } from '$lib/components/shell';
	import { ErrorState, Skeleton } from '$lib/components/ui';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import AddItem from './AddItem.svelte';
	import ItemRow from './ItemRow.svelte';
	import { moveTo } from './logic';
	import { t } from './messages';
	import { attempt, TaskShopping } from './store.svelte';

	let { taskId, heading = true }: { taskId: Id; heading?: boolean } = $props();

	// By value: the prop is re-read whenever the task object behind it changes, which must not
	// throw the loaded list (and an open form) away.
	const id = $derived(taskId);
	const shop = $derived(new TaskShopping(id));
	$effect(() => shop.connect());

	const canEdit = $derived(currentProject.canEdit);
	const currency = $derived(currentProject.currency);

	// ── reordering ──
	let list = $state<HTMLElement | null>(null);
	let drag = $state.raw<{ id: Id; items: ShoppingItem[] } | null>(null);
	let announcement = $state('');
	/** While dragging, the order under the pointer with the items' latest content. */
	const items = $derived(
		drag ? drag.items.map((i) => shop.find(i.id)).filter((i) => i !== undefined) : shop.items
	);

	function startDrag(e: PointerEvent, id: Id) {
		if (e.button !== 0) return;
		e.preventDefault();
		(e.currentTarget as HTMLElement).focus();
		drag = { id, items: shop.items };
		const move = (ev: PointerEvent) => {
			if (!drag || !list) return;
			// offsetTop ignores the running animation, so rows do not flicker back and forth.
			const y = ev.clientY - list.getBoundingClientRect().top;
			const others = [...list.children].filter(
				(el): el is HTMLElement => el instanceof HTMLElement && el.dataset.id !== String(id)
			);
			const to = others.filter((el) => el.offsetTop + el.offsetHeight / 2 < y).length;
			const from = drag.items.findIndex((i) => i.id === id);
			if (from >= 0 && to !== from) drag = { id, items: moveTo(drag.items, from, to) };
		};
		const stop = () => {
			window.removeEventListener('pointermove', move);
			window.removeEventListener('pointerup', drop);
			window.removeEventListener('pointercancel', cancel);
			window.removeEventListener('keydown', key, true);
		};
		const drop = () => {
			stop();
			const order = items;
			drag = null;
			void attempt(shop.reorder(order, id));
		};
		const cancel = () => {
			stop();
			drag = null;
		};
		const key = (ev: KeyboardEvent) => {
			if (ev.key !== 'Escape') return;
			ev.preventDefault();
			ev.stopPropagation();
			cancel();
		};
		window.addEventListener('pointermove', move);
		window.addEventListener('pointerup', drop);
		window.addEventListener('pointercancel', cancel);
		window.addEventListener('keydown', key, true);
	}

	async function moveByKey(e: KeyboardEvent, item: ShoppingItem) {
		const step = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0;
		if (!step) return;
		e.preventDefault();
		const from = shop.items.findIndex((i) => i.id === item.id);
		const to = from + step;
		if (to < 0 || to >= shop.items.length) return;
		const handle = e.currentTarget as HTMLElement;
		const done = attempt(shop.reorder(moveTo(shop.items, from, to), item.id));
		await tick();
		handle.focus(); // the row was moved in the document, which drops the focus
		announcement = t('item.moved', {
			name: item.name,
			position: to + 1,
			count: shop.items.length
		});
		await done;
	}
</script>

{#snippet figure(cents: number, label: string, strong = false)}
	<span class="whitespace-nowrap tabular">
		<span class={strong ? 'font-semibold text-fg' : ''}>{formatMoney(cents, currency)}</span>
		{label}
	</span>
{/snippet}

<section aria-label={t('list.title')}>
	<div
		class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 {heading ||
		shop.items.length
			? 'mb-2'
			: ''}"
	>
		{#if heading}<h3 class="text-sm font-semibold text-fg">{t('list.title')}</h3>{/if}
		{#if shop.items.length > 0}
			<p class="flex flex-wrap gap-x-3 text-[0.8125rem] text-muted">
				{#if shop.open.count > 0}
					{@render figure(shop.open.cents, t('list.open'), true)}
					{#if shop.open.unpriced > 0}
						<span>{t('plusUnpriced', { count: shop.open.unpriced })}</span>
					{/if}
				{/if}
				{#if shop.ordered.count > 0}{@render figure(shop.ordered.cents, t('list.ordered'))}{/if}
				{#if shop.bought.count > 0}{@render figure(shop.bought.cents, t('list.bought'))}{/if}
			</p>
		{/if}
	</div>

	{#if shop.error}
		<ErrorState error={shop.error} size="sm" onretry={() => shop.load()} />
	{:else if !shop.loaded}
		<div class="flex flex-col gap-2" aria-busy="true">
			<Skeleton class="h-11 w-full rounded-lg" />
			<Skeleton class="h-11 w-full rounded-lg" />
		</div>
	{:else}
		<div class="overflow-hidden rounded-xl border border-line bg-surface">
			{#if items.length > 0}
				<ul bind:this={list} class="relative divide-y divide-line">
					{#each items as item (item.id)}
						<li
							data-id={item.id}
							animate:flip={{ duration: 160 }}
							class="bg-surface {drag?.id === item.id ? 'z-10 bg-raised shadow-md' : ''}"
						>
							<ItemRow {item} {shop} {currency} {canEdit} class={canEdit ? '!pl-1.5' : ''}>
								{#snippet handle()}
									{#if canEdit}
										<button
											type="button"
											class="relative -mr-1.5 flex h-5 w-4 shrink-0 cursor-grab touch-none items-center justify-center rounded-xs text-subtle opacity-50 transition-opacity group-hover/item:opacity-100 before:absolute before:-inset-y-2.5 before:right-0 before:-left-1.5 focus-visible:opacity-100 active:cursor-grabbing"
											aria-label={t('item.move', { name: item.name })}
											onpointerdown={(e) => startDrag(e, item.id)}
											onkeydown={(e) => void moveByKey(e, item)}
										>
											<GripVertical size={14} aria-hidden="true" />
										</button>
									{/if}
								{/snippet}
							</ItemRow>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="px-4 py-4 text-[0.8125rem] text-muted">
					{canEdit ? t('list.empty') : t('list.emptyViewer')}
				</p>
			{/if}
			{#if canEdit}
				<div class="border-t border-line">
					{#key taskId}<AddItem {taskId} {shop} {currency} />{/key}
				</div>
			{/if}
		</div>
		{#if shop.items.length > 0 && currentProject.key}
			<a
				href={projectHref(currentProject.key, 'shopping')}
				class="mt-2 inline-flex items-center gap-1 text-xs text-muted hover:text-accent-text"
			>
				{t('list.showAll')}
				<ArrowRight size={12} aria-hidden="true" />
			</a>
		{/if}
	{/if}
	<span class="sr-only" aria-live="polite">{announcement}</span>
</section>
