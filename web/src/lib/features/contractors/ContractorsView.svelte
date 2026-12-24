<script lang="ts">
	/**
	 * Service providers of a project (route /p/{key}/contractors): what to do next, what it costs,
	 * the dates, all bookings; and the address book in a second tab. Tab and filters are in the
	 * URL (`?view=book`, `?stage=booked&who=12`).
	 */
	import { BookUser, HardHat, Plus } from '@lucide/svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { Contractor, Id } from '$lib/api';
	import {
		Button,
		EmptyState,
		ErrorState,
		PageHeader,
		SegmentedControl,
		Select,
		Skeleton,
		Tabs
	} from '$lib/components/ui';
	import { inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import AddDialog from './AddDialog.svelte';
	import AddressBook from './AddressBook.svelte';
	import Agenda from './Agenda.svelte';
	import CostSummary from './CostSummary.svelte';
	import {
		filterGroups,
		nextSteps,
		providersIn,
		STAGE_FILTERS,
		totalCosts,
		type StageFilter
	} from './logic';
	import { t } from './messages';
	import NextSteps from './NextSteps.svelte';
	import { ProjectCommissionData } from './store.svelte';
	import Suggestions from './Suggestions.svelte';
	import TaskGroup from './TaskGroup.svelte';

	const onPhone = inPhoneFrame();
	let { projectId }: { projectId: Id } = $props();

	const id = $derived(projectId);
	const store = $derived(new ProjectCommissionData(id));
	$effect(() => store.connect());

	let adding = $state(false);
	let entry = $state.raw<Contractor | 'new' | null>(null);

	// ── tab and filters, kept in the URL ──
	const params = $derived(page.url.searchParams);
	const tab = $derived(params.get('view') === 'book' ? 'book' : 'overview');
	const stage = $derived.by<StageFilter>(() => {
		const s = params.get('stage') as StageFilter | null;
		return s && STAGE_FILTERS.includes(s) ? s : 'all';
	});
	const EVERYBODY = 0;
	const who = $derived(Number(params.get('who')) || EVERYBODY);

	function go(change: Record<string, string | null>) {
		const url = new URL(page.url.href);
		url.hash = '';
		for (const [k, v] of Object.entries(change)) {
			if (v === null) url.searchParams.delete(k);
			else url.searchParams.set(k, v);
		}
		void goto(url.pathname + url.search, { replace: true, reset: false });
	}

	const groups = $derived(store.overview?.groups ?? []);
	const steps = $derived(store.overview ? nextSteps(store.overview) : { yours: [], waiting: [] });
	const visible = $derived(filterGroups(groups, stage, who === EVERYBODY ? null : who));
	const people = $derived([
		{ value: EVERYBODY, label: t('all.everybody') },
		...providersIn(groups).map((c) => ({ value: c.id, label: c.name }))
	]);
	const stages = $derived(STAGE_FILTERS.map((s) => ({ value: s, label: t(`filter.${s}`) })));
	const canEdit = $derived(currentProject.canEdit);
	const bookings = $derived(groups.reduce((n, g) => n + g.commissions.length, 0));
</script>

<PageHeader
	title={core('nav.contractors')}
	named={onPhone}
	count={bookings === 0
		? null
		: viewport.isMobile
			? String(bookings)
			: t('all.count', { count: bookings })}
	class="!pb-0"
>
	{#snippet actions()}
		{#if tab === 'book'}
			<Button variant="primary" icon={Plus} onclick={() => (entry = 'new')}>
				{t('book.newShort')}
			</Button>
		{:else if canEdit && groups.length > 0}
			<Button variant="primary" icon={Plus} onclick={() => (adding = true)}>{t('list.add')}</Button>
		{/if}
	{/snippet}
	<Tabs
		value={tab}
		tabs={[
			{ value: 'overview', label: t('tab.overview'), icon: HardHat },
			{ value: 'book', label: t('tab.book'), icon: BookUser }
		]}
		label={t('tab.label')}
		onchange={(v) => go({ view: v === 'book' ? 'book' : null })}
	/>
</PageHeader>

<div class="pt-4">
	{#if tab === 'book'}
		<AddressBook bind:entry />
	{:else if store.error}
		<ErrorState error={store.error} onretry={() => store.load()} />
	{:else if !store.loaded || !store.costs}
		<div class="flex flex-col gap-3 px-4 sm:px-6 lg:px-8" aria-busy="true">
			<div class="grid gap-3 lg:grid-cols-[minmax(17rem,1fr)_2fr]">
				<Skeleton class="h-29 w-full rounded-xl" />
				<Skeleton class="h-29 w-full rounded-xl" />
			</div>
			<Skeleton class="mt-6 h-72 w-full rounded-xl" />
		</div>
	{:else if groups.length === 0}
		{#if totalCosts(store.costs) > 0}<CostSummary costs={store.costs} />{/if}
		<EmptyState
			title={t('empty.title')}
			description={canEdit ? t('empty.body') : t('empty.viewer')}
		>
			{#if canEdit}
				<Button variant="primary" icon={Plus} onclick={() => (adding = true)}>
					{t('list.add')}
				</Button>
			{/if}
		</EmptyState>
	{:else}
		<CostSummary costs={store.costs} />

		<div
			class="grid items-start gap-6 px-4 pt-6 sm:px-6 lg:grid-cols-[minmax(0,2fr)_minmax(17rem,1fr)] lg:px-8"
		>
			<div class="flex min-w-0 flex-col gap-3">
				<!-- Here and not at the booking: its step may be gone from the list with the change. -->
				{#each groups.flatMap((g) => g.commissions) as c (c.id)}
					<Suggestions commission={c} class="rounded-xl border border-accent/40" />
				{/each}
				<NextSteps {steps} {store} currency={currentProject.currency} {canEdit} />
			</div>
			<Agenda appointments={store.overview?.appointments ?? []} />
		</div>

		<section
			id="bookings"
			class="flex scroll-mt-4 flex-col gap-3 px-4 pt-8 pb-10 sm:px-6 lg:px-8"
			aria-labelledby="all-bookings"
		>
			<div class="flex flex-wrap items-center gap-x-4 gap-y-2.5">
				<h2 id="all-bookings" class="text-[0.9375rem] font-semibold text-fg">{t('all.title')}</h2>
				<div class="flex max-w-full min-w-0 flex-wrap items-center gap-2 sm:ml-auto">
					<div class="-mx-1 max-w-full overflow-x-auto px-1 py-0.5">
						<SegmentedControl
							value={stage}
							options={stages}
							label={t('all.stage')}
							onchange={(s) => go({ stage: s === 'all' ? null : s })}
						/>
					</div>
					<Select
						class="w-48 max-sm:w-full"
						aria-label={t('all.who')}
						items={people}
						value={who}
						onchange={(v) => go({ who: v === EVERYBODY ? null : String(v) })}
					/>
				</div>
			</div>
			{#if visible.length === 0}
				<EmptyState size="sm" title={t('all.none')}>
					<Button onclick={() => go({ stage: null, who: null })}>{t('all.clear')}</Button>
				</EmptyState>
			{:else}
				{#each visible as group (group.task.id)}
					<TaskGroup {group} {store} />
				{/each}
			{/if}
		</section>
	{/if}
</div>

<AddDialog bind:open={adding} {store} />
