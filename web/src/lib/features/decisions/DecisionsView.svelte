<script lang="ts">
	/** `/p/{key}/decisions`: open decisions, the way into the review, and the decision log. */
	import { ArrowRight } from '@lucide/svelte';
	import { flip } from 'svelte/animate';
	import { cubicOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { fade } from 'svelte/transition';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { ProjectDecision } from '$lib/api';
	import { projectHref } from '$lib/components/shell';
	import {
		Button,
		EmptyState,
		ErrorState,
		PageHeader,
		Skeleton,
		Tabs,
		toast
	} from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { ProjectDecisions } from './decisions.svelte';
	import LogRow from './LogRow.svelte';
	import { parseReview } from './logic';
	import { t } from './messages';
	import OpenRow from './OpenRow.svelte';
	import ReviewMode from './ReviewMode.svelte';

	const list = new ProjectDecisions();
	const project = $derived(currentProject.project!);
	const canEdit = $derived(currentProject.canEdit);
	$effect(() => list.open(project.id));
	$effect(() => list.connect());

	// Tab and review are in the URL: a reload keeps them and the back button leaves the review.
	const tab = $derived(page.url.searchParams.get('tab') === 'decided' ? 'decided' : 'open');
	const review = $derived(parseReview(page.url.searchParams.get('review')));

	function urlWith(name: string, value: string | null): string {
		const url = new URL(page.url.href);
		if (value === null) url.searchParams.delete(name);
		else url.searchParams.set(name, value);
		return url.pathname + url.search;
	}
	const setTab = (next: 'open' | 'decided') =>
		void goto(urlWith('tab', next === 'open' ? null : next), { reset: false, replace: true });
	const startReview = () => void goto(urlWith('review', ''), { reset: false });
	const endReview = () => void goto(urlWith('review', null), { reset: false, replace: true });

	async function reopen(entry: ProjectDecision) {
		if (await list.reopen(entry.decision.id))
			toast.success(t('decision.reopened', { question: entry.decision.question }));
	}
	const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);
</script>

<div class="mx-auto w-full max-w-4xl">
	<PageHeader
		title={core('nav.decisions')}
		count={list.all.length > 0 ? t('view.count', { count: list.all.length }) : null}
	/>
	<div class="px-4 pb-16 sm:px-6 lg:px-8">
		{#if list.error}
			<ErrorState error={list.error} onretry={() => list.reload()} />
		{:else if !list.loaded}
			<div class="flex flex-col gap-3" aria-busy="true">
				<Skeleton class="h-28 w-full rounded-2xl" />
				<Skeleton class="mt-3 h-9 w-52" />
				{#each [1, 2, 3] as n (n)}<Skeleton class="h-32 w-full rounded-xl" />{/each}
			</div>
		{:else if list.all.length === 0}
			<EmptyState title={t('view.emptyTitle')} description={t('view.emptyText')}>
				<Button variant="primary" href={projectHref(project.key, 'board')}>
					{t('view.toBoard')}
				</Button>
			</EmptyState>
		{:else}
			{#if canEdit && list.openOnes.length > 0}
				<section
					class="relative mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-4 overflow-hidden rounded-2xl border border-accent/55 bg-surface px-5 py-5 shadow-md sm:px-7 sm:py-6"
				>
					<div
						class="pointer-events-none absolute inset-0 bg-gradient-to-br from-accent-soft to-transparent to-60%"
						aria-hidden="true"
					></div>
					<div class="relative min-w-0">
						<h2 class="text-xl font-semibold tracking-tight text-fg">
							{t('view.hero', { count: list.openOnes.length })}
						</h2>
						<p class="mt-1 text-sm text-pretty text-muted">{t('view.heroText')}</p>
					</div>
					<Button
						variant="primary"
						size="lg"
						iconRight={ArrowRight}
						class="relative phone:w-full"
						onclick={startReview}
					>
						{list.openOnes.length === 1 ? t('view.startOne') : t('view.start')}
					</Button>
				</section>
			{/if}

			<Tabs
				value={tab}
				onchange={setTab}
				label={t('view.tabs')}
				tabs={[
					{ value: 'open', label: t('view.open'), count: list.openOnes.length },
					{ value: 'decided', label: t('view.decided'), count: list.decidedOnes.length }
				]}
				class="mb-4"
			/>

			{#if tab === 'open'}
				{#if list.openOnes.length === 0}
					<EmptyState title={t('view.emptyDone')} description={t('view.emptyDoneText')}>
						<Button onclick={() => setTab('decided')}>{t('view.toLog')}</Button>
					</EmptyState>
				{:else}
					<ol class="flex flex-col gap-3" aria-label={t('view.listLabel')}>
						{#each list.openOnes as entry (entry.decision.id)}
							<li
								animate:flip={{ duration: ms(360), easing: cubicOut }}
								in:fade={{ duration: ms(200) }}
								out:fade={{ duration: ms(140) }}
							>
								<OpenRow
									{entry}
									{canEdit}
									href={canEdit
										? urlWith('review', String(entry.decision.id))
										: taskPanel.href(entry.task.ref)}
								/>
							</li>
						{/each}
					</ol>
				{/if}
			{:else if list.decidedOnes.length === 0}
				<EmptyState title={t('view.logEmptyTitle')} description={t('view.logEmptyText')}>
					<Button onclick={() => setTab('open')}>{t('view.toOpen')}</Button>
				</EmptyState>
			{:else}
				<ol
					class="divide-y divide-line rounded-xl border border-line bg-surface shadow-xs"
					aria-label={t('view.logLabel')}
				>
					{#each list.decidedOnes as entry (entry.decision.id)}
						<li in:fade={{ duration: ms(200) }}>
							<LogRow {entry} {canEdit} onreopen={() => reopen(entry)} />
						</li>
					{/each}
				</ol>
			{/if}
		{/if}
	</div>
</div>

{#if review.on && canEdit && list.loaded}
	<ReviewMode
		open={list.openOnes}
		all={list.all}
		startId={review.startId}
		onchanged={() => list.reload()}
		onclose={endReview}
	/>
{/if}
