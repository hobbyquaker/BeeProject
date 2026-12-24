<script lang="ts">
	/**
	 * Who does it: the bookings of a task, <TaskCommissions taskId={task.id} />.
	 * Loads and refreshes itself; needs the task's project in `currentProject` (currency, role).
	 * Mounted by the task panel, which has the title itself (`heading={false}`).
	 */
	import { ArrowRight, ChevronDown, Plus, UserPlus } from '@lucide/svelte';
	import { tick } from 'svelte';
	import type { Commission, Id } from '$lib/api';
	import { projectHref } from '$lib/components/shell';
	import { Button, ErrorState, Skeleton } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import BelowList from './BelowList.svelte';
	import CommissionCard from './CommissionCard.svelte';
	import CommissionForm from './CommissionForm.svelte';
	import { money, names } from './format';
	import {
		arrange,
		createData,
		draftForAnother,
		isBooked,
		partlyPaid,
		rivals,
		sums,
		type Draft
	} from './logic';
	import { t } from './messages';
	import { addAsSubtask } from './moves.svelte';
	import OfferCompare from './OfferCompare.svelte';
	import { turnDown } from './steps.svelte';
	import { TaskCommissionData } from './store.svelte';
	import Suggestions from './Suggestions.svelte';

	interface Props {
		taskId: Id;
		heading?: boolean;
		/** Where a subtask opens. */
		href?: (ref: string) => string;
	}
	let { taskId, heading = true, href = taskPanel.href }: Props = $props();

	// By value: the prop is re-read whenever the task object behind it changes, which must not
	// throw the loaded list (and an open form) away.
	const id = $derived(taskId);
	const store = $derived(new TaskCommissionData(id));
	$effect(() => store.connect());

	const canEdit = $derived(currentProject.canEdit);
	const task = $derived(tasks.get(id));
	/** Those of the subtasks count: with them the section is not empty. */
	const count = $derived(store.list.length + store.below.length);
	const currency = $derived(currentProject.currency);
	const parts = $derived(arrange(store.list));
	const sum = $derived(sums(store.list));
	/** Offers for a job that somebody else has got meanwhile. */
	const leftOver = $derived([
		...new Set(store.list.filter(isBooked).flatMap((c) => rivals(c, store.list)))
	]);

	/** The open form for a new booking. */
	let adding = $state.raw<{ draft?: Draft } | null>(null);
	let addButton = $state<HTMLElement | null>(null);
	let showRejected = $state(false);
	$effect(() => {
		void id;
		adding = null;
	});

	const another = (c: Commission) => (adding = { draft: draftForAnother(c) });
	async function close() {
		adding = null;
		await tick();
		addButton?.focus();
	}
</script>

{#snippet figure(text: string, strong = false)}
	<span class="whitespace-nowrap tabular {strong ? 'font-semibold text-fg' : ''}">{text}</span>
{/snippet}

<section aria-label={t('list.title')}>
	<div
		class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 {heading ||
		store.list.length > 0
			? 'mb-2'
			: ''}"
	>
		{#if heading}<h3 class="text-sm font-semibold text-fg">{t('list.title')}</h3>{/if}
		<p class="flex flex-wrap gap-x-3 text-[0.8125rem] text-muted">
			{#if sum.unpaid > 0}
				{@render figure(t('sum.unpaid', { money: money(sum.unpaid, currency) }), true)}
			{/if}
			{#if sum.booked > 0}
				{@render figure(
					t(
						store.list.some((c) => c.state === 'commissioned' && partlyPaid(c))
							? 'sum.bookedRest'
							: 'sum.booked',
						{ money: money(sum.booked, currency) }
					)
				)}
			{/if}
			{#if sum.paid > 0}
				{@render figure(t('sum.paid', { money: money(sum.paid, currency) }))}
			{/if}
			{#if sum.quoted !== null}
				{@render figure(t('sum.quoted', { money: money(sum.quoted, currency) }))}
			{/if}
		</p>
	</div>

	{#if store.error}
		<ErrorState error={store.error} size="sm" onretry={() => store.load()} />
	{:else if !store.loaded}
		<div aria-busy="true"><Skeleton class="h-28 w-full rounded-xl" /></div>
	{:else}
		<div class="flex flex-col gap-2.5">
			{#each parts.comparisons as offers (offers[0].id)}
				<div class="rounded-xl border border-line bg-sunken/50 p-2.5 sm:p-3">
					<div class="mb-2 flex flex-wrap items-center justify-between gap-x-3 pl-1">
						<p class="text-[0.8125rem] text-muted">
							{#if offers[0].title}
								<span class="font-semibold text-fg">{offers[0].title}</span>
								<span class="before:mx-1.5 before:content-['·']">
									{t('compare.title', { count: offers.length })}
								</span>
							{:else}
								<span class="font-semibold text-fg">
									{t('compare.title', { count: offers.length })}
								</span>
							{/if}
						</p>
						{#if canEdit}
							<Button size="sm" variant="ghost" icon={UserPlus} onclick={() => another(offers[0])}>
								{t('compare.another')}
							</Button>
						{/if}
					</div>
					<OfferCompare {offers} {store} {currency} {canEdit} onanother={another} />
				</div>
			{/each}

			{#if leftOver.length > 0 && canEdit}
				<div
					class="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg bg-accent-soft px-3.5 py-2.5 text-[0.8125rem]"
				>
					<p class="min-w-0 flex-1 basis-60 text-fg">
						{t('card.others', { names: names(leftOver), count: leftOver.length })}
					</p>
					<Button size="sm" onclick={() => void turnDown(store, leftOver)}>
						{t('card.rejectOthers')}
					</Button>
				</div>
			{/if}

			{#each parts.single as c (c.id)}
				<div class="overflow-hidden rounded-xl border border-line bg-surface">
					<CommissionCard
						commission={c}
						{store}
						{currency}
						{canEdit}
						onanother={() => another(c)}
					/>
					<Suggestions commission={c} class="border-t border-line" />
				</div>
			{/each}

			{#if parts.rejected.length > 0}
				<div>
					<button
						type="button"
						class="inline-flex items-center gap-1 rounded-sm text-[0.8125rem] text-muted hover:text-fg touch:min-h-10"
						aria-expanded={showRejected}
						onclick={() => (showRejected = !showRejected)}
					>
						<ChevronDown
							size={14}
							class="transition-transform {showRejected ? '' : '-rotate-90'}"
							aria-hidden="true"
						/>
						{t('list.rejected', { count: parts.rejected.length })}
					</button>
					{#if showRejected}
						<div
							class="mt-2 divide-y divide-line overflow-hidden rounded-xl border border-line bg-surface"
						>
							{#each parts.rejected as c (c.id)}
								<CommissionCard commission={c} {store} {currency} {canEdit} />
							{/each}
						</div>
					{/if}
				</div>
			{/if}

			{#if adding}
				<div class="rounded-xl border border-line bg-sunken/60 p-3.5 sm:p-4">
					{#key adding}
						<CommissionForm
							taskId={id}
							initial={adding.draft}
							{currency}
							splittable={!adding.draft && task?.parent_id === null}
							onsave={async (d, asSubtask) => {
								if (asSubtask && task) await addAsSubtask(store, task, createData(d));
								else await store.add(id, createData(d));
								await close();
							}}
							oncancel={close}
						/>
					{/key}
				</div>
			{:else if canEdit || count === 0}
				<div class="overflow-hidden rounded-xl border border-line bg-surface">
					{#if count === 0 && (heading || !canEdit)}
						<p
							class="px-4 py-4 text-[0.8125rem] text-muted {canEdit ? 'border-b border-line' : ''}"
						>
							{canEdit ? t('list.empty') : t('list.emptyViewer')}
						</p>
					{/if}
					{#if canEdit}
						<button
							bind:this={addButton}
							type="button"
							class="flex w-full items-center gap-2.5 px-3 py-2.5 text-left text-muted transition-colors hover:bg-hover hover:text-fg sm:px-4 touch:min-h-11"
							onclick={() => (adding = {})}
						>
							<Plus size={16} aria-hidden="true" />
							{store.list.length === 0 ? t('list.add') : t('list.addMore')}
						</button>
					{/if}
				</div>
			{/if}

			{#if store.below.length > 0}
				<div class="mt-1.5"><BelowList list={store.below} {currency} {href} /></div>
			{/if}
		</div>
		{#if count > 0 && currentProject.key}
			<a
				href={projectHref(currentProject.key, 'contractors')}
				class="mt-2 inline-flex items-center gap-1 text-xs text-muted hover:text-accent-text"
			>
				{t('list.showAll')}
				<ArrowRight size={12} aria-hidden="true" />
			</a>
		{/if}
	{/if}
</section>
