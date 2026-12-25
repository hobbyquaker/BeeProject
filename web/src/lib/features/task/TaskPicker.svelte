<script lang="ts">
	/** Find a task by title or number: a field with the matches below. For use in a Popover. */
	import { Plus, Search } from '@lucide/svelte';
	import { api, type Id, type TaskSummary } from '$lib/api';
	import { Input, Spinner, StatusDot, TaskRef } from '$lib/components/ui';
	import { projects } from '$lib/stores/projects.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';
	import TaskTitle from './TaskTitle.svelte';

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
		onpick: (task: TaskSummary) => void;
	}
	let {
		label,
		projectId,
		filter = () => true,
		error = null,
		busy = false,
		oncreate,
		onpick
	}: Props = $props();

	const uid = $props.id();
	let query = $state('');
	let active = $state(0);
	let loading = $state(true);
	let failed = $state<unknown>(null);
	let results = $state.raw<TaskSummary[]>([]);
	const shown = $derived(results.filter(filter).slice(0, 12));
	/** The new task stands first, so typing a title and Enter is enough. */
	const title = $derived(oncreate ? query.trim() : '');
	const offset = $derived(title ? 1 : 0);

	$effect(() => {
		const q = query.trim();
		const ctl = new AbortController();
		loading = true;
		const timer = setTimeout(
			() => {
				api.tasks
					.search(q, { projectId, limit: 40, signal: ctl.signal })
					.then((found) => {
						results = found;
						failed = null;
						active = 0;
						loading = false;
					})
					.catch((e) => {
						if (ctl.signal.aborted) return;
						failed = e;
						loading = false;
					});
			},
			q ? 150 : 0
		);
		return () => {
			clearTimeout(timer);
			ctl.abort();
		};
	});

	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown') active = Math.min(shown.length + offset - 1, active + 1);
		else if (e.key === 'ArrowUp') active = Math.max(0, active - 1);
		else if (e.key === 'Enter') {
			if (title && active === 0) {
				if (!busy) oncreate?.(title);
			} else if (shown[active - offset] && !busy && !loading) onpick(shown[active - offset]);
		} else return;
		e.preventDefault();
		document.getElementById(`${uid}-${active}`)?.scrollIntoView({ block: 'nearest' });
	}
</script>

<div class="w-[min(26rem,calc(100vw-2rem))] max-w-full p-1.5">
	<p class="px-1.5 pt-1 pb-2 text-[0.8125rem] font-medium text-fg">{label}</p>
	<Input
		bind:value={query}
		icon={Search}
		placeholder={t('picker.placeholder')}
		aria-label={label}
		role="combobox"
		aria-expanded="true"
		aria-controls="{uid}-list"
		aria-activedescendant={shown.length + offset ? `${uid}-${active}` : undefined}
		autocomplete="off"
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
	{#if !query.trim() && shown.length}
		<p class="px-2 pt-2 text-xs font-medium text-subtle">{t('picker.recent')}</p>
	{/if}
	<div id="{uid}-list" role="listbox" aria-label={label} class="mt-1 max-h-72 overflow-y-auto">
		{#if title}
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<div
				id="{uid}-0"
				role="option"
				tabindex="-1"
				aria-selected={active === 0}
				data-highlighted={active === 0 ? '' : undefined}
				class="bee-menu-item"
				onclick={() => !busy && oncreate?.(title)}
				onpointermove={() => (active = 0)}
			>
				<Plus size={15} class="shrink-0 text-accent-text" aria-hidden="true" />
				<span class="min-w-0 flex-1 truncate">{t('picker.create', { title })}</span>
			</div>
		{/if}
		{#each shown as task, n (task.id)}
			{const i = $derived(n + offset)}
			<!-- The keyboard stays in the field above (aria-activedescendant). -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<div
				id="{uid}-{i}"
				role="option"
				tabindex="-1"
				aria-selected={i === active}
				data-highlighted={i === active ? '' : undefined}
				class="bee-menu-item"
				onclick={() => !busy && onpick(task)}
				onpointermove={() => (active = i)}
			>
				<StatusDot category={task.status_category} />
				<TaskRef ref={task.ref} />
				<span class="min-w-0 flex-1"><TaskTitle {task} /></span>
				{#if projects.list.length > 1 && !projectId}
					<span class="max-w-28 shrink-0 truncate text-xs text-subtle">
						{projects.byId(task.project_id)?.name}
					</span>
				{/if}
			</div>
		{/each}
	</div>
	{#if !loading && !shown.length && !title}
		<p class="px-2 py-2 text-[0.8125rem] text-muted">
			{failed ? errorMessage(failed) : t('picker.nothing')}
		</p>
	{/if}
</div>
