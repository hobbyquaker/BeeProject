<script lang="ts">
	/**
	 * Find a task by title or number: a field with the matches below. For use in a Popover. It can
	 * also offer open decisions, and to make what is not there yet of what was typed: with nothing
	 * that fits, typing and Enter is enough.
	 */
	import { CircleHelp, Plus, Search } from '@lucide/svelte';
	import { api, type Id, type TaskSummary } from '$lib/api';
	import { Input, Spinner, StatusDot, TaskRef } from '$lib/components/ui';
	import {
		DecisionChoices,
		hasWords,
		type DecisionEntry
	} from '$lib/features/decisions/pick.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { parseTaskRef } from '$lib/utils/project';
	import { t } from './messages';
	import TaskTitle from './TaskTitle.svelte';
	import { titleOf } from './title';

	interface Props {
		label: string;
		/** Only tasks of this project. */
		projectId?: Id;
		/** Which of the found ones can be chosen. */
		filter?: (task: TaskSummary) => boolean;
		/** Why the last choice did not work. */
		error?: string | null;
		busy?: boolean;
		/** Offer to make a new task of what was typed. */
		oncreate?: (title: string) => void;
		/** Enter makes the new task, also when something fits. */
		preferNew?: boolean;
		/** Offer open decisions, too: those of this project first. */
		decisions?: {
			projectId: Id;
			filter: (entry: DecisionEntry) => boolean;
			onpick: (entry: DecisionEntry) => void;
			/** Make a new one of what was typed. */
			oncreate: (question: string) => void;
		};
		onpick: (task: TaskSummary) => void;
	}
	let {
		label,
		projectId,
		filter = () => true,
		error = null,
		busy = false,
		oncreate,
		preferNew = false,
		decisions,
		onpick
	}: Props = $props();

	const uid = $props.id();
	let query = $state('');
	const typed = $derived(query.trim());
	let failed = $state<unknown>(null);
	let found = $state.raw<{ query: string; tasks: TaskSummary[] } | null>(null);
	const choices = new DecisionChoices();
	const askedFor = $derived(decisions?.projectId);
	$effect(() => (askedFor === undefined ? undefined : choices.load(askedFor, 'open')));
	const loading = $derived(
		(found?.query !== typed && !failed) || (!!decisions && !choices.entries && !choices.failed)
	);

	type Row =
		| { kind: 'task'; key: string; task: TaskSummary; fits: boolean }
		| { kind: 'decision'; key: string; entry: DecisionEntry; fits: boolean }
		| { kind: 'newTask' | 'newDecision'; key: string };

	/** A question is a decision: those come first then, and Enter makes one. */
	const asks = $derived(!!decisions && typed.endsWith('?'));
	const matches = $derived.by((): Row[] => {
		// The search also looks into descriptions: such a match is offered, but Enter does not take it for a new title.
		const found_: Row[] = (found?.tasks ?? [])
			.filter(filter)
			.slice(0, 12)
			.map((task) => ({
				kind: 'task',
				key: `t${task.id}`,
				task,
				fits: task.status_category !== 'done' && hasWords(typed, task.ref, titleOf(task))
			}));
		const open: Row[] = !decisions
			? []
			: (choices.entries ?? [])
					.filter(
						(e) =>
							decisions.filter(e) && hasWords(typed, e.decision.question, e.task.title, e.task.ref)
					)
					.slice(0, typed ? 8 : 4)
					.map((entry) => ({
						kind: 'decision',
						key: `d${entry.decision.id}`,
						entry,
						fits: true
					}));
		return asks ? [...open, ...found_] : [...found_, ...open];
	});
	const makes = $derived.by((): Row[] => {
		// The number of a task means that task.
		const key = parseTaskRef(typed)?.key;
		if (!typed || projects.list.some((p) => p.key === key)) return [];
		const task: Row[] = oncreate ? [{ kind: 'newTask', key: 'newTask' }] : [];
		const decision: Row[] = decisions ? [{ kind: 'newDecision', key: 'newDecision' }] : [];
		return asks ? [...decision, ...task] : [...task, ...decision];
	});
	const rows = $derived([...matches, ...makes]);
	/** What Enter does unless another row was chosen: what fits, else the new one. */
	const usual = $derived.by(() => {
		if (!makes.length) return 0;
		const fit = preferNew ? -1 : matches.findIndex((r) => 'fits' in r && r.fits);
		return fit >= 0 ? fit : matches.length;
	});
	let moved = $state<number | null>(null);
	const active = $derived(Math.min(moved ?? usual, rows.length - 1));
	const current = $derived(rows[active] as Row | undefined);
	const idOf = (row: Row) => `${uid}-${row.key}`;

	$effect(() => {
		const q = typed;
		const ctl = new AbortController();
		failed = null;
		const timer = setTimeout(
			() => {
				api.tasks
					.search(q, { projectId, limit: 40, signal: ctl.signal })
					.then((tasks) => {
						found = { query: q, tasks };
						moved = null;
					})
					.catch((e) => {
						if (!ctl.signal.aborted) failed = e;
					});
			},
			q ? 150 : 0
		);
		return () => {
			clearTimeout(timer);
			ctl.abort();
		};
	});

	/** Enter came before the answer: it counts once it is clear that nothing fits. */
	let early = $state<string | null>(null);
	$effect(() => {
		if (early === null || loading) return;
		const go = early === typed && (current?.kind === 'newTask' || current?.kind === 'newDecision');
		early = null;
		if (go) choose(current);
	});

	function choose(row: Row | undefined) {
		if (!row || busy) return;
		if (row.kind === 'task') onpick(row.task);
		else if (row.kind === 'decision') decisions?.onpick(row.entry);
		else if (row.kind === 'newTask') oncreate?.(typed);
		else decisions?.oncreate(typed);
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		const count = rows.length;
		if (e.key === 'ArrowDown') moved = count ? (active + 1) % count : null;
		else if (e.key === 'ArrowUp') moved = count ? (active - 1 + count) % count : null;
		else if (e.key === 'Enter') {
			// Before the answer is there only what was looked for or pointed at counts, not a list from before.
			const meant =
				moved !== null || (preferNew && typed) || (current && 'fits' in current && current.fits);
			if (loading && !meant) early = typed && makes.length ? typed : null;
			else choose(current);
		} else return;
		e.preventDefault();
		if (current) document.getElementById(idOf(current))?.scrollIntoView({ block: 'nearest' });
	}
</script>

{#snippet option(row: Row, n: number)}
	<!-- The keyboard stays in the field above (aria-activedescendant). -->
	<!-- svelte-ignore a11y_click_events_have_key_events -->
	<div
		id={idOf(row)}
		role="option"
		tabindex="-1"
		aria-selected={n === active}
		data-highlighted={n === active ? '' : undefined}
		class="bee-menu-item"
		onclick={() => choose(row)}
		onpointermove={() => (moved = n)}
	>
		{#if row.kind === 'task'}
			<StatusDot category={row.task.status_category} />
			<TaskRef ref={row.task.ref} />
			<span class="min-w-0 flex-1"><TaskTitle task={row.task} /></span>
			{#if projects.list.length > 1 && !projectId}
				<span class="max-w-28 shrink-0 truncate text-xs text-subtle">
					{projects.byId(row.task.project_id)?.name}
				</span>
			{/if}
		{:else if row.kind === 'decision'}
			<CircleHelp size={15} class="shrink-0 text-accent-text" aria-hidden="true" />
			<span class="min-w-0 flex-1 truncate">{row.entry.decision.question}</span>
			<span class="max-w-32 shrink-0 truncate text-xs text-subtle">{titleOf(row.entry.task)}</span>
		{:else}
			{#if row.kind === 'newTask'}
				<Plus size={15} class="shrink-0 text-accent-text" aria-hidden="true" />
			{:else}
				<CircleHelp size={15} class="shrink-0 text-accent-text" aria-hidden="true" />
			{/if}
			<span class="min-w-0 flex-1 truncate">
				{t(row.kind === 'newTask' ? 'picker.create' : 'picker.createDecision', { title: typed })}
			</span>
		{/if}
	</div>
{/snippet}

<div class="w-[min(26rem,calc(100vw-2rem))] max-w-full p-1.5">
	<p class="px-1.5 pt-1 pb-2 text-[0.8125rem] font-medium text-fg">{label}</p>
	<Input
		bind:value={query}
		icon={Search}
		placeholder={t(oncreate ? 'picker.placeholderNew' : 'picker.placeholder')}
		aria-label={label}
		role="combobox"
		aria-expanded="true"
		aria-controls="{uid}-list"
		aria-activedescendant={current ? idOf(current) : undefined}
		autocomplete="off"
		oninput={() => {
			moved = null;
			early = null;
		}}
		{onkeydown}
	>
		{#snippet trailing()}{#if loading || busy}<Spinner size={14} />{/if}{/snippet}
	</Input>
	{#if error}
		<p
			class="mt-1.5 rounded-md bg-danger-soft px-2.5 py-2 text-[0.8125rem] text-danger-text"
			role="alert"
		>
			{error}
		</p>
	{/if}
	{#if oncreate && !typed}
		<p class="px-2 pt-2 text-xs text-pretty text-muted">
			{t(decisions ? 'picker.hintDecision' : 'picker.hint')}
		</p>
	{/if}
	<div id="{uid}-list" role="listbox" aria-label={label} class="mt-1">
		{#if matches.length}
			<div class="max-h-72 overflow-y-auto" role="presentation">
				{#each matches as row, n (row.key)}
					{#if !typed && row.kind !== matches[n - 1]?.kind}
						<p class="px-2 pt-2 pb-0.5 text-xs font-medium text-subtle" role="presentation">
							{t(row.kind === 'task' ? 'picker.recent' : 'picker.decisions')}
						</p>
					{/if}
					{@render option(row, n)}
				{/each}
			</div>
		{/if}
		<!-- Always in sight, however much fits. -->
		{#if makes.length}
			<div class={matches.length ? 'mt-1 border-t border-line pt-1' : ''} role="presentation">
				{#each makes as row, n (row.key)}{@render option(row, matches.length + n)}{/each}
			</div>
		{/if}
	</div>
	{#if !loading && !rows.length}
		<p class="px-2 py-2 text-[0.8125rem] text-muted">
			{failed ? errorMessage(failed) : t('picker.nothing')}
		</p>
	{/if}
</div>
