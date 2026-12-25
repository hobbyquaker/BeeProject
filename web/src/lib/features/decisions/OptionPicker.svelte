<script lang="ts">
	/**
	 * Choose an option of a decision, for "this task is only needed if …": the decisions of the
	 * open project first, then those of the person's others. For use in a Popover.
	 */
	import { Check, CircleHelp, Search } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import { api, type Decision, type Id, type TaskSummary } from '$lib/api';
	import { Input, Spinner } from '$lib/components/ui';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';

	interface Props {
		projectId: Id;
		/** The task that will depend on it: its own decisions cannot be chosen. */
		taskId: Id;
		/** Options it depends on already. */
		taken: ReadonlySet<Id>;
		error?: string | null;
		busy?: boolean;
		onpick: (optionId: Id) => void;
	}
	let { projectId, taskId, taken, error = null, busy = false, onpick }: Props = $props();

	const uid = $props.id();
	let query = $state('');
	let active = $state(0);
	let entries = $state.raw<{ decision: Decision; task: TaskSummary }[] | null>(null);
	let failed = $state<unknown>(null);

	$effect(() => {
		const ctl = new AbortController();
		const load = (id: Id) => api.decisions.forProject(id, { state: 'all', signal: ctl.signal });
		entries = null;
		const add = (lists: { decision: Decision; task: TaskSummary }[][]) => {
			if (ctl.signal.aborted) return;
			const more = lists.flat();
			tasks.setMany(more.map((e) => e.task));
			entries = [...(untrack(() => entries) ?? []), ...more];
		};
		// Once per opening: the list of projects is loaded again whenever something changes in one.
		const others = untrack(() => projects.list.map((p) => p.id).filter((id) => id !== projectId));
		// Those of the open project are what is mostly meant: they do not wait for the others.
		load(projectId)
			.then((own) => add([own]))
			.then(() => Promise.all(others.map(load)))
			.then(add)
			.catch((e) => !ctl.signal.aborted && (failed = e));
		return () => ctl.abort();
	});

	const shown = $derived.by(() => {
		const words = query.toLowerCase().split(/\s+/).filter(Boolean);
		return (entries ?? [])
			.filter(({ decision: d, task }) => {
				if (task.id === taskId) return false;
				const text = [d.question, task.title, task.ref, ...d.options.map((o) => o.title)]
					.join(' ')
					.toLowerCase();
				return words.every((w) => text.includes(w));
			})
			.map((e) => ({ ...e, options: e.decision.options.filter((o) => !taken.has(o.id)) }))
			.filter((e) => e.options.length)
			.slice(0, 20);
	});
	const flat = $derived(shown.flatMap((e) => e.options.map((o) => o.id)));

	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown') active = Math.min(flat.length - 1, active + 1);
		else if (e.key === 'ArrowUp') active = Math.max(0, active - 1);
		else if (e.key === 'Enter') {
			if (flat[active] !== undefined && !busy) onpick(flat[active]);
		} else return;
		e.preventDefault();
		document.getElementById(`${uid}-${flat[active]}`)?.scrollIntoView({ block: 'nearest' });
	}
</script>

<div class="w-[min(26rem,calc(100vw-2rem))] max-w-full p-1.5">
	<p class="px-1.5 pt-1 pb-2 text-[0.8125rem] font-medium text-fg">{t('need.pick')}</p>
	<Input
		bind:value={query}
		icon={Search}
		placeholder={t('need.search')}
		aria-label={t('need.pick')}
		role="combobox"
		aria-expanded="true"
		aria-controls="{uid}-list"
		aria-activedescendant={flat.length ? `${uid}-${flat[active]}` : undefined}
		autocomplete="off"
		oninput={() => (active = 0)}
		{onkeydown}
	>
		{#snippet trailing()}{#if (!entries && !failed) || busy}<Spinner size={14} />{/if}{/snippet}
	</Input>
	{#if error}
		<p
			class="mt-1.5 rounded-md bg-danger-soft px-2.5 py-2 text-[0.8125rem] text-danger-text"
			role="alert"
		>
			{error}
		</p>
	{/if}
	<div
		id="{uid}-list"
		role="listbox"
		aria-label={t('need.pick')}
		class="mt-1 max-h-80 overflow-y-auto"
	>
		{#each shown as { decision, task, options } (decision.id)}
			<div role="group" aria-labelledby="{uid}-q{decision.id}" class="pb-1.5">
				<div id="{uid}-q{decision.id}" class="flex items-start gap-2 px-2 pt-2 pb-1">
					{#if decision.state === 'open'}
						<CircleHelp size={15} class="mt-0.5 shrink-0 text-accent-text" aria-hidden="true" />
					{:else}
						<Check size={15} class="mt-0.5 shrink-0 text-success-text" aria-hidden="true" />
					{/if}
					<span class="min-w-0">
						<span class="block text-[0.8125rem] leading-5 font-semibold text-pretty">
							{decision.question}
						</span>
						<span class="flex min-w-0 gap-1.5 text-xs text-muted">
							{#if task.project_id !== projectId}
								<span class="shrink-0">{projects.byId(task.project_id)?.name} ·</span>
							{/if}
							<TaskTitle {task} parentClass="" />
						</span>
					</span>
				</div>
				{#each options as option (option.id)}
					<!-- The keyboard stays in the field above (aria-activedescendant). -->
					<!-- svelte-ignore a11y_click_events_have_key_events -->
					<div
						id="{uid}-{option.id}"
						role="option"
						tabindex="-1"
						aria-selected={option.id === flat[active]}
						data-highlighted={option.id === flat[active] ? '' : undefined}
						class="bee-menu-item pl-[1.9rem]!"
						onclick={() => !busy && onpick(option.id)}
						onpointermove={() => (active = flat.indexOf(option.id))}
					>
						<span class="min-w-0 flex-1 truncate">{option.title}</span>
						{#if decision.chosen_option_id === option.id}
							<span class="shrink-0 text-xs text-success-text">{t('option.chosen')}</span>
						{/if}
					</div>
				{/each}
			</div>
		{/each}
	</div>
	{#if (entries || failed) && !shown.length}
		<p class="px-2 py-2 text-[0.8125rem] text-pretty text-muted">
			{failed ? errorMessage(failed) : t(query.trim() ? 'need.nothing' : 'need.none')}
		</p>
	{/if}
</div>
