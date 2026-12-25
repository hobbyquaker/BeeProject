<script lang="ts">
	/**
	 * What to buy in a project (route /p/{key}/shopping): the sums, then the items by task in the
	 * todo order or by shop. Filter and grouping are in the URL (`?state=ordered&shop=obi.de&by=shop`).
	 */
	import { Copy, ListTodo, Plus, Store } from '@lucide/svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { Id, ShoppingItem } from '$lib/api';
	import {
		Button,
		EmptyState,
		ErrorState,
		IconButton,
		PageHeader,
		SegmentedControl,
		Select,
		Skeleton,
		toast,
		Toolbar
	} from '$lib/components/ui';
	import { formatMoney, t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import AddDialog from './AddDialog.svelte';
	import { copyText } from './browser';
	import Headline from './Headline.svelte';
	import {
		filterGroups,
		groupByVendor,
		NO_VENDOR,
		sections,
		STATE_FILTERS,
		sum,
		toMarkdown,
		vendorCounts,
		type Filter,
		type StateFilter,
		type Sum
	} from './logic';
	import { fullTitle } from '$lib/features/task/title';
	import { t } from './messages';
	import { ProjectShopping } from './store.svelte';
	import TaskGroup from './TaskGroup.svelte';
	import TickProblems from './TickProblems.svelte';
	import VendorCard from './VendorCard.svelte';

	let { projectId }: { projectId: Id } = $props();

	// By value: the prop is re-read whenever the project object behind it changes, which must not
	// throw the loaded list (and an open form) away.
	const id = $derived(projectId);
	const shop = $derived(new ProjectShopping(id));
	$effect(() => shop.connect());

	let adding = $state(false);

	// ── filter and grouping, kept in the URL ──
	const ALL = '*';
	const params = $derived(page.url.searchParams);
	const stateFilter = $derived.by<StateFilter>(() => {
		const s = params.get('state') as StateFilter | null;
		return s && STATE_FILTERS.includes(s) ? s : 'open';
	});
	const vendor = $derived(params.get('shop'));
	const by = $derived(params.get('by') === 'shop' ? 'shop' : 'task');
	/** Items changed under the current filter stay where they are, so a tick can be taken back. */
	const keep = new SvelteSet<Id>();
	const filter = $derived<Filter>({ state: stateFilter, vendor, keep });

	function go(change: Record<string, string | null>) {
		const url = new URL(page.url.href);
		for (const [k, v] of Object.entries(change)) {
			if (v === null) url.searchParams.delete(k);
			else url.searchParams.set(k, v);
		}
		keep.clear();
		void goto(url.pathname + url.search, { replace: true, reset: false });
	}
	const setFilter = (s: StateFilter) => go({ state: s === 'open' ? null : s });

	const visible = $derived(filterGroups(shop.groups, filter));
	const parts = $derived(sections(visible));
	const vendors = $derived(groupByVendor(visible));
	const vendorItems = $derived([
		{ value: ALL, label: t('filter.allVendors') },
		...vendorCounts(shop.items.filter((i) => i.vendor === vendor || filterFits(i))).map((v) => ({
			value: v.vendor,
			label: `${v.vendor === NO_VENDOR ? t('filter.noVendor') : v.vendor} (${v.count})`
		}))
	]);
	function filterFits(i: ShoppingItem): boolean {
		return filterGroups([{ items: [i] } as never], { state: stateFilter, vendor: null }).length > 0;
	}

	/** The sum that fits what is listed: ordered things when looking at the ordered ones. */
	function total(items: readonly ShoppingItem[]): Sum {
		return sum(items, stateFilter === 'ordered' || stateFilter === 'bought' ? stateFilter : 'open');
	}

	const stateOptions = $derived(
		(['open', 'ordered', 'bought', 'all'] as const).map((s) => ({
			value: s as StateFilter,
			label: s === 'all' ? t('filter.all') : core(`shoppingState.${s}`)
		}))
	);
	const allDone = $derived(stateFilter === 'open' && vendor === null);

	async function copy() {
		const lists =
			by === 'shop'
				? vendors.map((v) => ({
						title: v.vendor ?? t('filter.noVendor'),
						items: v.entries.map((e) => e.item)
					}))
				: visible.map((g) => ({
						title: `${g.task.ref} ${fullTitle(g.task, g.parent)}`,
						items: g.items
					}));
		const text = toMarkdown(`${t('list.title')}: ${currentProject.project?.name ?? ''}`, lists, {
			money: (c) => formatMoney(c, currentProject.currency),
			ordered: core('shoppingState.ordered'),
			total: t('copy.total')
		});
		if (await copyText(text)) toast.success(t('copied'));
		else toast.error(t('copyFailed'));
	}
</script>

{#snippet addButton()}
	<Button variant="primary" icon={Plus} onclick={() => (adding = true)}>{t('form.addMore')}</Button>
{/snippet}

<PageHeader
	title={core('nav.shopping')}
	count={shop.items.length > 0 ? t('count', { count: shop.items.length }) : null}
>
	{#snippet actions()}
		{#if shop.items.length > 0}
			<IconButton
				icon={Copy}
				label={t('copy')}
				disabled={visible.length === 0}
				onclick={() => void copy()}
			/>
			{#if currentProject.canEdit}{@render addButton()}{/if}
		{/if}
	{/snippet}
</PageHeader>

<TickProblems projectId={id} class="mx-4 mb-5 sm:mx-6 lg:mx-8" />

{#if shop.error}
	<ErrorState error={shop.error} onretry={() => shop.load()} />
{:else if !shop.loaded}
	<div class="flex flex-col gap-3 px-4 sm:px-6 lg:px-8" aria-busy="true">
		<div class="grid gap-3 lg:grid-cols-[minmax(17rem,1fr)_2fr]">
			<Skeleton class="h-29 w-full rounded-xl" />
			<Skeleton class="h-29 w-full rounded-xl" />
		</div>
		<Skeleton class="mt-6 h-44 w-full rounded-xl" />
		<Skeleton class="h-44 w-full rounded-xl" />
	</div>
{:else if shop.items.length === 0}
	<EmptyState
		title={t('empty.title')}
		description={currentProject.canEdit ? t('empty.body') : t('empty.viewer')}
	>
		{#if currentProject.canEdit}{@render addButton()}{/if}
	</EmptyState>
{:else}
	<Headline figures={shop.headline} state={stateFilter} onpick={setFilter} />

	<Toolbar class="px-4 pt-5 pb-3 sm:px-6 lg:px-8">
		<div class="-mx-1 max-w-full overflow-x-auto px-1 py-0.5 max-sm:w-full">
			<SegmentedControl
				value={stateFilter}
				options={stateOptions}
				label={t('filter.state')}
				onchange={setFilter}
			/>
		</div>
		<Select
			class="w-44 max-sm:w-auto max-sm:min-w-0 max-sm:flex-1 max-sm:basis-28"
			aria-label={t('filter.vendor')}
			items={vendorItems}
			value={vendor ?? ALL}
			onchange={(v) => go({ shop: v === ALL ? null : v })}
		/>
		<SegmentedControl
			class="sm:ml-auto"
			value={by}
			options={[
				{ value: 'task', label: t('by.task'), icon: viewport.isMobile ? undefined : ListTodo },
				{ value: 'shop', label: t('by.vendor'), icon: viewport.isMobile ? undefined : Store }
			]}
			label={t('by.label')}
			onchange={(v) => go({ by: v === 'shop' ? 'shop' : null })}
		/>
	</Toolbar>

	<div class="flex flex-col gap-6 px-4 pb-10 sm:px-6 lg:px-8">
		{#if visible.length === 0}
			<EmptyState
				size={allDone ? 'md' : 'sm'}
				title={allDone ? t('filter.doneTitle') : t('filter.none')}
				description={allDone ? t('filter.doneBody') : undefined}
			>
				<Button onclick={() => go({ state: 'all', shop: null })}>{t('filter.clear')}</Button>
			</EmptyState>
		{:else if by === 'shop'}
			<div class="flex flex-col gap-3">
				{#each vendors as group (group.vendor)}
					<VendorCard
						{group}
						total={total(group.entries.map((e) => e.item))}
						{shop}
						onchange={(i) => keep.add(i.id)}
					/>
				{/each}
			</div>
		{:else}
			{#each parts as part (part.id)}
				<section class="flex flex-col gap-3" aria-labelledby="shopping-{part.id}">
					<div class="flex flex-wrap items-baseline gap-x-2.5">
						<h2 id="shopping-{part.id}" class="text-[0.9375rem] font-semibold text-fg">
							{t(`section.${part.id}`)}
						</h2>
						<p class="text-[0.8125rem] text-muted">{t(`section.${part.id}Hint`)}</p>
					</div>
					{#each part.groups as group (group.task.id)}
						<TaskGroup {group} total={total(group.items)} {shop} onchange={(i) => keep.add(i.id)} />
					{/each}
				</section>
			{/each}
		{/if}
	</div>
{/if}

<AddDialog bind:open={adding} {shop} />
