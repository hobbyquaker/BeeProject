<script lang="ts">
	/** Which task the graph shows: all of them, or the subtasks of one. */
	import { Check, ChevronDown, Focus, GitFork, Search } from '@lucide/svelte';
	import type { TaskSummary } from '$lib/api';
	import { Button, Input, Popover, StatusDot, TaskRef } from '$lib/components/ui';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { t } from './messages';

	interface Props {
		/** The tasks with subtasks. */
		options: readonly TaskSummary[];
		current: TaskSummary | null;
		onpick: (task: TaskSummary | null) => void;
	}
	let { options, current, onpick }: Props = $props();

	const uid = $props.id();
	let open = $state(false);
	let query = $state('');
	let active = $state(0);

	const words = $derived(query.toLowerCase().split(/\s+/).filter(Boolean));
	const found = $derived(
		options.filter((o) => {
			const text = `${o.ref} ${o.title}`.toLowerCase();
			return words.every((w) => text.includes(w));
		})
	);
	/** `null` is "all tasks"; it is not something one searches for. */
	const rows = $derived<(TaskSummary | null)[]>(words.length ? found : [null, ...found]);

	$effect(() => {
		if (!open) return;
		query = '';
		active = Math.max(0, current ? options.findIndex((o) => o.id === current.id) + 1 : 0);
	});

	function pick(task: TaskSummary | null) {
		open = false;
		onpick(task);
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown') active = Math.min(rows.length - 1, active + 1);
		else if (e.key === 'ArrowUp') active = Math.max(0, active - 1);
		else if (e.key === 'Enter') {
			if (rows[active] !== undefined) pick(rows[active]);
		} else return;
		e.preventDefault();
		document.getElementById(`${uid}-${active}`)?.scrollIntoView({ block: 'nearest' });
	}
</script>

<Popover bind:open align="end" label={t('graph.focus.pick')}>
	{#snippet trigger(props)}
		<Button
			{...props}
			icon={current && viewport.isMobile ? undefined : Focus}
			iconRight={ChevronDown}
			class="max-w-60 min-w-0 lying:max-md:max-w-36 {current
				? 'max-sm:max-w-36'
				: 'max-sm:max-w-48'}"
			aria-label={t('graph.focus.button', { title: current?.title ?? t('graph.focus.all') })}
		>
			<span class="truncate">{current?.title ?? t('graph.focus.all')}</span>
		</Button>
	{/snippet}
	<div class="w-[min(22rem,calc(100vw-2rem))] p-1.5">
		<Input
			bind:value={query}
			icon={Search}
			placeholder={t('graph.focus.search')}
			aria-label={t('graph.focus.pick')}
			role="combobox"
			aria-expanded="true"
			aria-controls="{uid}-list"
			aria-activedescendant={rows.length ? `${uid}-${active}` : undefined}
			autocomplete="off"
			oninput={() => (active = 0)}
			{onkeydown}
		/>
		<div
			id="{uid}-list"
			role="listbox"
			aria-label={t('graph.focus.pick')}
			class="mt-1 max-h-80 overflow-y-auto"
		>
			{#each rows as task, i (task?.id ?? 0)}
				{const chosen = $derived((task?.id ?? null) === (current?.id ?? null))}
				<!-- The keyboard stays in the field above (aria-activedescendant). -->
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<div
					id="{uid}-{i}"
					role="option"
					tabindex="-1"
					aria-selected={i === active}
					data-highlighted={i === active ? '' : undefined}
					class="bee-menu-item {task ? '' : 'mb-1'}"
					onclick={() => pick(task)}
					onpointermove={() => (active = i)}
				>
					{#if task}
						<StatusDot category={task.status_category} />
						<TaskRef ref={task.ref} />
						<span class="min-w-0 flex-1 truncate">{task.title}</span>
						<span class="shrink-0 text-xs text-subtle tabular">
							{task.subtask_done_count}/{task.subtask_count}
						</span>
					{:else}
						<GitFork size={16} class="text-muted" aria-hidden="true" />
						<span class="min-w-0 flex-1 font-medium">{t('graph.focus.all')}</span>
					{/if}
					{#if chosen}<Check size={15} class="shrink-0 text-accent-text" aria-hidden="true" />{/if}
				</div>
			{/each}
		</div>
		{#if !found.length}
			<p class="px-2 py-2 text-[0.8125rem] text-muted">
				{t(options.length ? 'graph.focus.nothing' : 'graph.focus.none')}
			</p>
		{/if}
	</div>
</Popover>
