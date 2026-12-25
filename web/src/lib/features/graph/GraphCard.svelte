<script lang="ts">
	/**
	 * A task in the graph: a small card in the colour of its status category. When the graph is
	 * zoomed out (`compact`), only a large title is left, so the picture stays readable.
	 */
	import { ArrowUpRight, CircleHelp, Hourglass, Lock } from '@lucide/svelte';
	import { isRestricted, type TaskLink } from '$lib/api';
	import { Assignees, PriorityIcon, ProjectMark, StatusDot, TaskRef } from '$lib/components/ui';
	import { inAllProjects } from '$lib/features/all/context';
	import { projectFilter } from '$lib/features/all/filter.svelte';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import { t as decisions } from '$lib/features/decisions/messages';
	import { isOver, notNeededText, waitText } from '$lib/features/decisions/need';
	import { t as core } from '$lib/i18n/index.svelte';
	import { projectOf, statusOf } from '$lib/stores/allProjects.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { NODE_H, NODE_W } from './layout';
	import { t } from './messages';

	interface Props {
		task: TaskLink;
		x: number;
		y: number;
		compact: boolean;
		/** Part of the highlighted chain, or the chain is another one. */
		mark: 'none' | 'focus' | 'chain' | 'dim';
		selected: boolean;
		width?: number;
		height?: number;
		/** Few cards: larger text and one more line of it. */
		large?: boolean;
		/** Among its siblings: without the parent's name in front. */
		bare?: boolean;
		/** In the graph of one task: a card from elsewhere, and what it is in a word. */
		outside?: string | null;
		/** Where a click leads, instead of opening the task. */
		href?: string;
		onfollow?: () => void;
		/** An arrow is held over it. */
		drop?: 'ok' | 'bad' | null;
	}
	let {
		task,
		x,
		y,
		compact,
		mark,
		selected,
		width = NODE_W,
		height = NODE_H,
		large = false,
		bare = false,
		outside = null,
		href,
		onfollow,
		drop = null
	}: Props = $props();

	/** Among all projects every card says which one it is from, and foreign is what is switched off. */
	const everywhere = inAllProjects();
	const project = $derived(
		everywhere && !isRestricted(task) ? projectOf(task.project_id) : undefined
	);
	const foreign = $derived(
		!isRestricted(task) &&
			(everywhere ? !projectFilter.has(task.project_id) : task.project_id !== currentProject.id)
	);
	const projectKey = $derived(task.ref.slice(0, task.ref.lastIndexOf('-')));
	const projectName = $derived(projects.byKey(projectKey)?.name ?? projectKey);
	const color = $derived(
		isRestricted(task) ? 'var(--subtle)' : `var(--cat-${task.status_category})`
	);
	/** The parent part of a subtask's name; a done task is muted as a whole. */
	const faint = $derived(!isRestricted(task) && isOver(task) ? '' : 'text-muted font-normal');
	/** It waits for a decision: it may be needed, or not. */
	const waits = $derived(!isRestricted(task) && !isOver(task) && task.waiting_decisions.length > 0);
	const lost = $derived(isRestricted(task) ? null : task.not_needed);
	const status = $derived(isRestricted(task) ? undefined : statusOf(task.status_id));
	const box = $derived(
		'absolute top-0 left-0 flex overflow-hidden rounded-lg border text-left shadow-xs outline-none select-none ' +
			'transition-[opacity,box-shadow,transform,border-color,background-color] duration-300 ease-out motion-reduce:transition-none hover:shadow-md ' +
			'focus-visible:ring-[3px] focus-visible:ring-ring ' +
			(mark === 'dim'
				? 'opacity-25 '
				: lost
					? 'opacity-65 hover:opacity-100 focus-visible:opacity-100 '
					: '') +
			(drop === 'ok'
				? 'shadow-md ring-3 ring-accent '
				: drop === 'bad'
					? 'ring-3 ring-danger '
					: mark === 'focus' || selected
						? 'shadow-md ring-2 ring-accent '
						: '') +
			(foreign || outside !== null || lost || waits || isRestricted(task) ? 'border-dashed ' : '') +
			(outside !== null && mark === 'none' ? 'opacity-70 hover:opacity-100 ' : '')
	);
	const style = $derived(
		`width:${width}px;height:${height}px;transform:translate(${x}px,${y}px);` +
			`border-color:color-mix(in oklab, ${color} 50%, var(--line));` +
			`background-color:color-mix(in oklab, ${color} ${outside !== null ? 3 : compact ? 20 : 9}%, var(--surface));`
	);
</script>

{#if isRestricted(task)}
	<div data-node={task.id} class="{box} items-center gap-2.5 px-3.5 text-muted" {style}>
		<Lock size={compact ? 24 : 15} class="shrink-0" aria-hidden="true" />
		{#if compact}
			<span class="font-mono text-xl">{task.ref}</span>
		{:else}
			<span class="min-w-0">
				<TaskRef ref={task.ref} />
				<span class="line-clamp-2 text-xs leading-4">{core('task.restricted')}</span>
			</span>
		{/if}
	</div>
{:else}
	<a
		href={href ?? taskPanel.href(task.ref)}
		data-node={task.id}
		draggable="false"
		class={box}
		{style}
		onclick={(e) => !(e.ctrlKey || e.metaKey || e.shiftKey) && onfollow?.()}
		aria-current={selected || undefined}
		title={foreign ? t('graph.otherProject', { name: projectName }) : undefined}
	>
		{#if project}<ProjectMark {project} as="tab" />{/if}
		<span
			class="shrink-0 {compact ? 'w-2' : 'w-1'}"
			style="background-color:{color}"
			aria-hidden="true"
		></span>
		{#if compact}
			<span class="flex min-w-0 flex-1 items-center px-3">
				<span
					class="{!large
						? 'line-clamp-2 text-[1.375rem] leading-[1.6rem]'
						: outside === null
							? 'line-clamp-3 text-[1.3125rem] leading-6'
							: 'line-clamp-3 text-[1.1875rem] leading-[1.4rem]'} font-semibold tracking-tight [overflow-wrap:anywhere] hyphens-auto text-fg [hyphenate-limit-chars:14_5_5] {isOver(
						task
					)
						? 'text-muted line-through decoration-1'
						: ''}"
				>
					<TaskTitle {task} {bare} wrap cap parentClass={faint} />
				</span>
				<span class="sr-only">
					{task.ref}
					{outside ?? ''}
					{lost ? notNeededText(lost) : task.waiting_decisions.map(waitText).join(', ')}
				</span>
				{#if outside !== null && !foreign}
					<ArrowUpRight
						size={22}
						class="ml-auto shrink-0 self-start text-muted"
						aria-hidden="true"
					/>
				{/if}
				{#if foreign}
					<span
						class="ml-auto shrink-0 self-start rounded-md bg-accent-soft px-1.5 font-mono text-base font-semibold text-accent-text"
					>
						{projectKey}
					</span>
				{/if}
			</span>
		{:else}
			<span class="flex min-w-0 flex-1 flex-col px-2.5 py-2">
				<span class="flex items-center gap-1.5">
					<StatusDot
						category={task.status_category}
						color={foreign ? null : status?.color}
						label={status?.name}
						size={13}
					/>
					{#if project}
						<TaskMark {task} done={task.status_category === 'done'} tip={false} />
					{:else if foreign}
						<span
							class="rounded-sm bg-accent-soft px-1 font-mono text-[0.6875rem] leading-4 font-semibold tracking-tight text-accent-text tabular"
						>
							{task.ref}
						</span>
						<span class="sr-only">{t('graph.otherProject', { name: projectName })}</span>
					{:else}
						<TaskRef ref={task.ref} done={task.status_category === 'done'} />
					{/if}
					<PriorityIcon priority={task.priority} size={13} />
					{#if lost}
						<span
							class="rounded-full border border-dashed border-line-strong px-1.5 text-[0.6875rem] leading-4 font-semibold text-muted"
							title={notNeededText(lost)}
						>
							{decisions('need.word')}
						</span>
					{:else if task.waiting_decisions.length && task.status_category !== 'done'}
						{const text = $derived(task.waiting_decisions.map(waitText).join(', '))}
						<span class="flex text-accent-text" role="img" aria-label={text} title={text}>
							<CircleHelp size={13} strokeWidth={2.3} aria-hidden="true" />
						</span>
					{:else if task.blocked && task.status_category !== 'done'}
						<span class="flex text-subtle" role="img" aria-label={t('graph.blocked')}>
							<Hourglass size={12} aria-hidden="true" />
						</span>
					{/if}
					{#if outside !== null}
						<span
							class="ml-auto inline-flex min-w-0 items-center gap-0.5 text-[0.6875rem] leading-4 text-muted"
						>
							<span class="truncate">{outside}</span>
							<ArrowUpRight size={12} class="shrink-0" aria-hidden="true" />
						</span>
					{:else}<Assignees users={task.assignees} size="xs" class="ml-auto" />{/if}
				</span>
				<span
					class="mt-1 line-clamp-2 font-medium {large
						? 'text-[0.9375rem] leading-[1.2rem]'
						: 'text-[0.8125rem] leading-[1.05rem]'} {lost
						? 'text-muted line-through decoration-line-strong'
						: task.status_category === 'done'
							? 'text-muted'
							: 'text-fg'}"
				>
					<TaskTitle {task} {bare} wrap cap parentClass={faint} />
				</span>
			</span>
		{/if}
	</a>
{/if}
