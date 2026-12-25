<script lang="ts">
	/**
	 * "Entscheiden": the review of task 22 as cards. Pick, decide, next; a swipe to the left leaves
	 * a question for later, one to the right goes back. What was decided is the second tab.
	 */
	import { ArrowLeft, Check, CircleAlert, SkipForward } from '@lucide/svelte';
	import { tick, untrack } from 'svelte';
	import { cubicOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { fade, fly } from 'svelte/transition';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, type ProjectDecision } from '$lib/api';
	import {
		Button,
		EmptyState,
		ErrorState,
		IconButton,
		SegmentedControl,
		Skeleton,
		toast
	} from '$lib/components/ui';
	import { DecisionsView, ProjectDecisions, Review } from '$lib/features/decisions';
	import { parseReview } from '$lib/features/decisions/logic';
	import LogRow from '$lib/features/decisions/LogRow.svelte';
	import { t as decisions } from '$lib/features/decisions/messages';
	import ReviewQuestion from '$lib/features/decisions/ReviewQuestion.svelte';
	import ReviewSummary from '$lib/features/decisions/ReviewSummary.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';
	import { frame, phone } from './phone.svelte';
	import { swipeable, type Direction } from './swipe';

	const project = $derived(currentProject.project!);
	const projectId = $derived(project.id);
	const canEdit = $derived(currentProject.canEdit);
	const list = new ProjectDecisions();
	$effect(() => list.open(projectId));
	$effect(() => list.connect());

	const tab = $derived(page.url.searchParams.get('tab') === 'decided' ? 'decided' : 'open');
	function setTab(next: 'open' | 'decided') {
		const url = new URL(page.url.href);
		if (next === 'open') url.searchParams.delete('tab');
		else url.searchParams.set('tab', next);
		void goto(url.pathname + url.search, { reset: false, replace: true });
	}

	const review = new Review({ pause: prefersReducedMotion.current ? 0 : 420 });
	let started = false;
	$effect(() => {
		if (!list.loaded) return;
		const { all, openOnes } = list;
		untrack(() => {
			// Once at the start, and again when the first new question comes in.
			if (!started || (review.phase === 'empty' && openOnes.length > 0)) {
				review.start(openOnes, parseReview(page.url.searchParams.get('review')).startId);
				started = true;
			} else review.sync(all);
		});
	});

	const step = $derived(review.current);
	const stepId = $derived(review.phase === 'review' ? step?.entry.decision.id : review.phase);
	let scroller = $state<HTMLElement>();
	let error = $state.raw<unknown>(null);
	$effect(() => {
		void stepId;
		error = null;
		scroller?.scrollTo?.({ top: 0 });
	});

	async function decide() {
		error = null;
		try {
			await review.decide();
			navigator.vibrate?.(10);
		} catch (e) {
			error = e;
			void list.reload();
		}
	}
	async function addOption(title: string): Promise<boolean> {
		const id = review.current?.entry.decision.id;
		if (!id) return false;
		try {
			const d = await api.decisions.addOption(id, { title });
			await list.reload();
			await tick();
			const added = d.options.at(-1);
			if (added && review.current?.entry.decision.id === id) review.pick(added.id);
			return true;
		} catch (e) {
			toast.error(e);
			return false;
		}
	}
	async function reopen(entry: ProjectDecision) {
		if (await list.reopen(entry.decision.id))
			toast.success(decisions('decision.reopened', { question: entry.decision.question }));
	}

	// ── the card under the finger ──
	let offset = $state(0);
	let armed = $state<Direction | null>(null);
	let moving = $state(false);
	const swipe = swipeable({
		can: (d) => review.phase === 'review' && !review.busy && (d === 'left' || review.canGoBack),
		onmove(x, dir) {
			moving = true;
			offset = x;
			armed = dir;
		},
		onend(dir) {
			moving = false;
			offset = 0;
			armed = null;
			if (dir === 'left') review.skip();
			else if (dir === 'right') review.back();
		}
	});
	const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);
	const answered = $derived(step?.state === 'decided' || step?.state === 'elsewhere');
</script>

<svelte:head><title>{t('tab.decisions')} · BeeProject</title></svelte:head>

{#snippet progress()}
	{#if review.phase === 'review' && review.total > 1}
		<div class="flex shrink-0 items-center gap-3 px-4 py-1 lying:p-0">
			<div class="flex h-1.5 min-w-0 flex-1 gap-1 lying:hidden" aria-hidden="true">
				{#each review.steps as s, i (s.entry.decision.id)}
					<span
						class="h-full min-w-1 flex-1 rounded-full transition-colors duration-300 {s.state ===
							'decided' || s.state === 'elsewhere'
							? 'bg-success'
							: i === review.index
								? 'bg-accent'
								: s.state === 'skipped'
									? 'bg-subtle/60'
									: 'bg-line-strong/70'}"
					></span>
				{/each}
			</div>
			<span class="shrink-0 text-[0.8125rem] font-medium text-muted tabular" aria-live="polite">
				{decisions('review.progress', { n: review.index + 1, total: review.total })}
			</span>
		</div>
	{/if}
{/snippet}

{#snippet buttons()}
	<IconButton
		icon={ArrowLeft}
		size="lg"
		label={t('decide.back')}
		tooltip={false}
		disabled={!review.canGoBack}
		onclick={() => review.back()}
	/>
	<Button size="lg" class="flex-1" disabled={review.busy} onclick={() => review.skip()}>
		{t('decide.skip')}
	</Button>
	<Button
		variant="primary"
		size="lg"
		class="flex-[1.3]"
		icon={review.confirmed ? Check : undefined}
		loading={review.saving}
		disabled={!review.canDecide && !review.confirmed}
		onclick={decide}
	>
		{review.unchanged && !review.confirmed
			? decisions('review.next')
			: answered && !review.confirmed
				? decisions('review.change')
				: decisions('review.decide')}
	</Button>
{/snippet}

{#if !canEdit}
	<div class="h-full overflow-y-auto"><DecisionsView /></div>
{:else if list.error}
	<ErrorState error={list.error} onretry={() => list.reload()} />
{:else if !list.loaded}
	<div class="flex flex-col gap-3 px-4 pt-4" aria-busy="true">
		<Skeleton class="h-10 w-full" />
		<Skeleton class="mt-4 h-8 w-4/5" />
		<Skeleton class="h-36 w-full rounded-2xl" />
		<Skeleton class="h-36 w-full rounded-2xl" />
	</div>
{:else if list.all.length === 0}
	<EmptyState title={decisions('view.emptyTitle')} description={decisions('view.emptyText')}>
		<Button href="/m/{project.key}/todo">{t('decide.toTodo')}</Button>
	</EmptyState>
{:else}
	<div class="flex h-full flex-col">
		<!-- A phone lying on its side has the buttons up here: no line at the bottom. -->
		<div
			class="bee-bar shrink-0 px-3 pt-3 pb-2 lying:flex lying:items-center lying:gap-3 lying:border-b lying:border-line lying:py-1"
		>
			<SegmentedControl
				class="grid! w-full grid-cols-2 lying:w-auto lying:shrink [&>*]:justify-center"
				value={tab}
				options={[
					{ value: 'open', label: `${decisions('view.open')} (${list.openOnes.length})` },
					{ value: 'decided', label: `${decisions('view.decided')} (${list.decidedOnes.length})` }
				]}
				label={decisions('view.tabs')}
				onchange={setTab}
			/>
			{#if phone.lying && tab === 'open'}
				{@render progress()}
				{#if review.phase === 'review'}
					<div class="ml-auto flex items-center gap-1.5">{@render buttons()}</div>
				{/if}
			{/if}
		</div>

		{#if tab === 'decided'}
			<div
				class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 pt-1 pb-6 lying:pt-2 lying:pb-[calc(1.5rem+var(--safe-bottom))]"
			>
				{#if list.decidedOnes.length === 0}
					<EmptyState
						title={decisions('view.logEmptyTitle')}
						description={decisions('view.logEmptyText')}
					>
						<Button onclick={() => setTab('open')}>{decisions('view.toOpen')}</Button>
					</EmptyState>
				{:else}
					<ol
						class="divide-y divide-line rounded-2xl border border-line bg-surface"
						aria-label={decisions('view.logLabel')}
					>
						{#each list.decidedOnes as entry (entry.decision.id)}
							<li><LogRow {entry} {canEdit} onreopen={() => void reopen(entry)} /></li>
						{/each}
					</ol>
				{/if}
			</div>
		{:else}
			{#if !phone.lying}{@render progress()}{/if}

			<div
				bind:this={scroller}
				class="relative min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain"
			>
				<div class="grid min-h-full" {@attach swipe}>
					{#key stepId}
						<div
							class="col-start-1 row-start-1 min-w-0"
							in:fly={{
								x: 60 * review.direction,
								duration: ms(280),
								delay: ms(70),
								easing: cubicOut
							}}
							out:fade={{ duration: ms(90) }}
						>
							<div
								class="px-4 pt-3 pb-8 lying:pb-[calc(2rem+var(--safe-bottom))] {moving
									? ''
									: 'transition-transform duration-250 ease-out'}"
								style={offset
									? `transform: translateX(${offset}px) rotate(${offset / 90}deg)`
									: undefined}
							>
								{#if step}
									<ReviewQuestion {review} {step} onaddoption={addOption} />
								{:else if review.phase === 'summary'}
									<ReviewSummary {review} onclose={() => void goto(`/m/${project.key}/todo`)} />
								{:else}
									<EmptyState
										title={decisions('view.emptyDone')}
										description={decisions('view.emptyDoneText')}
									>
										<Button href="/m/{project.key}/todo">{t('decide.toTodo')}</Button>
									</EmptyState>
								{/if}
							</div>
						</div>
					{/key}
				</div>
				{#if offset !== 0 && Math.abs(offset) > 12}
					<div
						class="pointer-events-none sticky bottom-1/2 z-10 flex px-4 {offset < 0
							? 'justify-end'
							: ''}"
						aria-hidden="true"
					>
						<span
							class="inline-flex h-11 items-center gap-2 rounded-full px-4 text-sm font-semibold shadow-lg transition-colors {armed
								? 'bg-accent text-on-accent'
								: 'bg-raised text-muted'}"
						>
							{#if offset < 0}
								{t('decide.skip')}<SkipForward size={18} />
							{:else}
								<ArrowLeft size={18} />{t('decide.back')}
							{/if}
						</span>
					</div>
				{/if}
			</div>

			{#if review.phase === 'review' && !frame.typing && (!phone.lying || error)}
				<footer class="shrink-0 border-t border-line bg-surface">
					{#if error}
						<p
							class="flex items-center gap-2 px-4 pt-3 text-sm text-danger-text lying:pt-2 lying:pb-[calc(0.5rem+var(--safe-bottom))]"
							role="alert"
						>
							<CircleAlert size={16} class="shrink-0" aria-hidden="true" />{errorMessage(error)}
						</p>
					{/if}
					{#if !phone.lying}
						<div class="flex items-center gap-2 px-3 py-2.5">{@render buttons()}</div>
					{/if}
				</footer>
			{/if}
		{/if}
	</div>
{/if}
