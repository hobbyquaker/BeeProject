<script lang="ts">
	/**
	 * "Einkaufen": the list for the shop. What is left and what it costs stays in sight, a tap puts
	 * a thing in the cart. The data and the rules are the shopping overview's (task 20).
	 */
	import { ChevronDown } from '@lucide/svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { slide } from 'svelte/transition';
	import { prefersReducedMotion } from 'svelte/motion';
	import type { Id } from '$lib/api';
	import { Button, EmptyState, ErrorState, SegmentedControl, Skeleton } from '$lib/components/ui';
	import { NO_VENDOR, vendorCounts, type VendorEntry } from '$lib/features/shopping/logic';
	import TickProblems from '$lib/features/shopping/TickProblems.svelte';
	import { t as shopping } from '$lib/features/shopping/messages';
	import { attempt, ProjectShopping } from '$lib/features/shopping/store.svelte';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import AddItemSheet from './AddItemSheet.svelte';
	import ItemSheet from './ItemSheet.svelte';
	import { t } from './messages';
	import { frame, phone } from './phone.svelte';
	import ShoppingRow from './ShoppingRow.svelte';
	import { plan } from './trip';

	const project = $derived(currentProject.project!);
	// By value: the project object is replaced by every live update, the list must stay.
	const id = $derived(project.id);
	const shop = $derived(new ProjectShopping(id));
	$effect(() => shop.connect());
	$effect(() => frame.onRefresh(() => shop.load()));

	let adding = $state(false);
	$effect(() => {
		if (currentProject.canEdit)
			return frame.onFab({ label: t('shop.add'), run: () => (adding = true) });
	});

	const by = $derived(phone.shoppingBy.value === 'task' ? 'task' : 'shop');
	let vendor = $state<string | null>(null);
	const keep = new SvelteSet<Id>();
	const trip = $derived(plan(shop.groups, { by, vendor, keep }));

	/** The shops one still has to go to, also those just finished on this trip. */
	const vendors = $derived(
		vendorCounts(shop.items.filter((i) => i.state === 'open' || keep.has(i.id))).map((v) => ({
			vendor: v.vendor,
			left: shop.items.filter((i) => i.state === 'open' && (i.vendor ?? NO_VENDOR) === v.vendor)
				.length
		}))
	);
	// The shop that was picked has nothing on the list any more.
	$effect(() => {
		if (shop.loaded && vendor !== null && !vendors.some((v) => v.vendor === vendor)) vendor = null;
	});

	function tick(e: VendorEntry) {
		keep.add(e.item.id);
		navigator.vibrate?.(8);
		void attempt(shop.setState(e.item, e.item.state === 'bought' ? 'open' : 'bought'));
	}

	let detail = $state.raw<VendorEntry | null>(null);
	const unfolded = new SvelteSet<string>();
	const money = (cents: number) => formatMoney(cents, currentProject.currency);
	const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);
</script>

<svelte:head><title>{t('tab.shopping')} · BeeProject</title></svelte:head>

{#snippet rows(entries: readonly VendorEntry[], showTask: boolean, showVendor: boolean)}
	<ul class="divide-y divide-line overflow-hidden rounded-2xl border border-line bg-surface">
		{#each entries as entry (entry.item.id)}
			<li>
				<ShoppingRow
					{entry}
					{showTask}
					{showVendor}
					ontick={() => tick(entry)}
					onmore={() => (detail = entry)}
				/>
			</li>
		{/each}
	</ul>
{/snippet}

{#snippet fold(key: 'ordered' | 'bought', entries: readonly VendorEntry[])}
	{#if entries.length > 0}
		{const open = $derived(unfolded.has(key))}
		<section>
			<h2>
				<button
					type="button"
					class="flex min-h-12 w-full items-center gap-2 rounded-xl px-2 text-left text-[0.9375rem] font-semibold text-muted active:bg-hover"
					aria-expanded={open}
					onclick={() => (open ? unfolded.delete(key) : unfolded.add(key))}
				>
					{t(`shop.${key}`)}
					<span class="font-normal text-subtle tabular">{entries.length}</span>
					<ChevronDown
						size={20}
						class="ml-auto transition-transform duration-200 {open ? 'rotate-180' : ''}"
						aria-hidden="true"
					/>
				</button>
			</h2>
			{#if open}
				<div class="mt-1" transition:slide={{ duration: ms(200) }}>
					{@render rows(entries, true, true)}
				</div>
			{/if}
		</section>
	{/if}
{/snippet}

<TickProblems projectId={id} class="mx-3 mt-3" />

{#if shop.error}
	<ErrorState error={shop.error} onretry={() => shop.load()} />
{:else if !shop.loaded}
	<div class="flex flex-col gap-3 px-3 pt-3" aria-busy="true">
		<Skeleton class="h-14 w-full rounded-2xl" />
		<Skeleton class="h-10 w-full" />
		<Skeleton class="h-72 w-full rounded-2xl" />
	</div>
{:else if shop.items.length === 0}
	<EmptyState
		title={shopping('empty.title')}
		description={currentProject.canEdit ? shopping('empty.body') : shopping('empty.viewer')}
	>
		{#if currentProject.canEdit}
			<Button variant="primary" size="lg" onclick={() => (adding = true)}>{t('shop.add')}</Button>
		{/if}
	</EmptyState>
{:else}
	<header
		class="sticky top-0 z-20 border-b border-line bg-canvas/92 px-4 pt-2.5 pb-3 backdrop-blur-md lying:flex lying:min-h-11 lying:flex-row-reverse lying:items-center lying:gap-3 lying:py-0"
	>
		<div
			class="flex items-baseline justify-between gap-3 lying:ml-auto lying:shrink-0"
			aria-live="polite"
		>
			<p class="text-[0.9375rem] text-muted lying:text-sm">
				<span class="lying:sr-only">{t('shop.left')}:</span>
				<span class="font-medium text-fg">{t('shop.count', { count: trip.left.count })}</span>
			</p>
			<p class="text-xl font-semibold tracking-tight text-fg tabular lying:text-base">
				{trip.left.unpriced > 0 && trip.left.cents > 0
					? t('shop.atLeast', { money: money(trip.left.cents) })
					: money(trip.left.cents)}
			</p>
		</div>
		{#if vendors.length > 1}
			<div
				class="-mx-4 mt-2.5 flex [scrollbar-width:none] gap-2 overflow-x-auto px-4 lying:mt-0 lying:mr-0 lying:min-w-0 lying:flex-1 lying:gap-1.5 lying:py-1"
				role="group"
				aria-label={shopping('filter.vendor')}
			>
				{#each [null, ...vendors] as v (v?.vendor ?? '*')}
					{const value = $derived(v ? v.vendor : null)}
					{const on = $derived(vendor === value)}
					<button
						type="button"
						aria-pressed={on}
						class="relative inline-flex h-11 shrink-0 items-center gap-1.5 rounded-full border px-4 text-sm font-medium transition-colors lying:h-9 lying:px-3 lying:before:absolute lying:before:inset-x-0 lying:before:-inset-y-1 {on
							? 'border-accent bg-accent text-on-accent'
							: 'border-line-strong bg-surface text-fg'}"
						onclick={() => (vendor = value)}
					>
						{v ? v.vendor || t('shop.noShop') : t('shop.allShops')}
						{#if v}<span class="tabular {on ? '' : 'text-subtle'}">{v.left}</span>{/if}
					</button>
				{/each}
			</div>
		{/if}
	</header>

	<div class="flex flex-col gap-5 px-3 pt-3 pb-28 lying:gap-3 lying:pt-2 lying:pb-16">
		<SegmentedControl
			class="grid! w-full grid-cols-2 [&>*]:justify-center"
			value={by}
			options={[
				{ value: 'shop', label: t('shop.byShop') },
				{ value: 'task', label: t('shop.byTask') }
			]}
			label={t('shop.by')}
			onchange={(v) => (phone.shoppingBy.value = v === 'task' ? 'task' : null)}
		/>

		{#if trip.left.count === 0}
			<EmptyState
				size="sm"
				title={t('shop.allDone')}
				description={t('shop.allDoneHint')}
				class="!py-2"
			/>
		{/if}
		{#each trip.groups as group (group.key)}
			<section>
				<div class="flex items-baseline justify-between gap-3 px-2 pb-1.5">
					<h2 class="min-w-0 truncate text-[0.9375rem] font-semibold text-fg">
						{#if group.task}
							<a href={taskPanel.href(group.task.ref)} class="-my-2 inline-block py-2">
								{group.title}
							</a>
						{:else}
							{group.title ?? t('shop.noShop')}
						{/if}
					</h2>
					<p class="shrink-0 text-[0.8125rem] text-muted tabular">
						{#if group.left.cents > 0}{money(group.left.cents)}{/if}
						{#if group.left.unpriced > 0}
							{#if group.left.cents > 0}+{/if}
							{t('shop.unpriced', { count: group.left.unpriced })}
						{/if}
					</p>
				</div>
				{@render rows(group.entries, by === 'shop', by === 'task')}
			</section>
		{/each}

		<div class="flex flex-col">
			{@render fold('ordered', trip.ordered)}
			{@render fold('bought', trip.bought)}
		</div>
	</div>
{/if}

<AddItemSheet
	bind:open={adding}
	{shop}
	{vendor}
	vendors={vendorCounts(shop.items)
		.map((v) => v.vendor)
		.filter((v) => v !== NO_VENDOR)}
/>
<ItemSheet entry={detail} {shop} onclose={() => (detail = null)} />
