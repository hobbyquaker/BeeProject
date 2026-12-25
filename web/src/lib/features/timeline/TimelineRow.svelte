<script lang="ts">
	/**
	 * One task in the timeline: the sticky cell on the left (status, ref, title, who) and its
	 * bar on the time axis. What a bar looks like is decided in `model.ts` (`barOf`); this
	 * component only draws it and reports pointer and key input to the view.
	 */
	import { Check, ChevronRight, CircleHelp, Flag, Lock, TriangleAlert } from '@lucide/svelte';
	import { Assignees, ProjectMark, StatusDot, Tooltip } from '$lib/components/ui';
	import { inAllProjects } from '$lib/features/all/context';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import { isOver, notNeededText, waitText } from '$lib/features/decisions/need';
	import NotNeeded from '$lib/features/decisions/NotNeeded.svelte';
	import { formatDate } from '$lib/i18n/index.svelte';
	import { projectOf, statusOf } from '$lib/stores/allProjects.svelte';
	import { projectColor } from '$lib/utils/projectColor';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tt } from './messages';
	import { dateOfDay, type Bar, type DragMode, type TaskRow, type Violation } from './model';

	interface Props {
		row: TaskRow;
		bar: Bar;
		/** Pixels from the top of the body. */
		top: number;
		height: number;
		/** Width of the sticky cell. */
		leftWidth: number;
		/** The first day of the axis and the width of a day. */
		firstDay: number;
		dayWidth: number;
		canEdit: boolean;
		/** Narrow screen: only the title on the left. */
		compact: boolean;
		/** On a phone lying on its side: less of an indent. */
		lying?: boolean;
		/** The row stands below the heading of its project. */
		underProject?: boolean;
		/** Being dragged or moved by keyboard right now. */
		active: boolean;
		/** The dependency its dates contradict, if any. */
		violation: { kind: Violation; ref: string } | null;
		onstart: (e: PointerEvent, mode: DragMode | 'draw') => void;
		onkey: (e: KeyboardEvent, mode: DragMode | 'draw') => void;
		onopen: (e: MouseEvent) => void;
		ontoggle: () => void;
		onhover: (anchor: HTMLElement | null) => void;
	}
	let {
		row,
		bar,
		top,
		height,
		leftWidth,
		firstDay,
		dayWidth,
		canEdit,
		compact,
		lying = false,
		underProject = false,
		active,
		violation,
		onstart,
		onkey,
		onopen,
		ontoggle,
		onhover
	}: Props = $props();

	const task = $derived(row.task);
	const status = $derived(statusOf(task.status_id));
	const everywhere = inAllProjects();
	const project = $derived(everywhere ? projectOf(task.project_id) : undefined);
	const done = $derived(task.status_category === 'done');
	const over = $derived(isOver(task));
	const sub = $derived(row.depth === 1);

	const x = (day: number) => (day - firstDay) * dayWidth;
	const barHeight = $derived(sub ? 14 : 20);
	const left = $derived(bar.start === null ? 0 : x(bar.start) + 1.5);
	const width = $derived(
		bar.start === null || bar.end === null ? 0 : Math.max(x(bar.end + 1) - 1.5 - left, 6)
	);
	const dueCenter = $derived(bar.due === null ? 0 : x(bar.due) + dayWidth / 2);
	const plannedCenter = $derived(
		bar.plannedMarker === null ? 0 : x(bar.plannedMarker) + dayWidth / 2
	);
	const progress = $derived(
		task.subtask_count > 0 ? task.subtask_done_count / task.subtask_count : null
	);
	const wide = $derived(width >= 22);
	const overrunWidth = $derived(
		bar.overrunEnd === null ? 0 : x(bar.overrunEnd) + dayWidth / 2 - (left + width)
	);

	const dates = $derived.by(() => {
		const parts: string[] = [];
		if (bar.kind === 'none') return tt('tl.bar.noDates');
		if (bar.kind !== 'due' && bar.start !== null) parts.push(formatDate(dateOfDay(bar.start)));
		if (bar.kind === 'done' && bar.end !== null) parts.push(formatDate(dateOfDay(bar.end)));
		else if (bar.due !== null) parts.push(formatDate(dateOfDay(bar.due)));
		return parts.join(' – ');
	});
	const label = $derived(
		[
			tt('tl.bar.label', { ref: task.ref, title: task.title, dates }),
			task.not_needed && notNeededText(task.not_needed)
		]
			.filter(Boolean)
			.join(', ')
	);

	// The ghost of a due marker that follows the pointer on a row without dates.
	let ghost = $state<number | null>(null);
	function trackDay(e: PointerEvent): number {
		const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
		return firstDay + Math.floor((e.clientX - rect.left) / dayWidth);
	}
</script>

<div
	class={['tl-row', { 'tl-sub': sub, 'tl-active': active, 'tl-not-needed': task.not_needed }]}
	style="top:{top}px;height:{height}px;--c:var(--cat-{task.status_category})"
	data-row={task.ref}
>
	<div
		class="tl-cell"
		data-project-color={project ? projectColor(project) : undefined}
		style="width:{leftWidth}px;padding-left:{(compact ? 6 : 10) + row.depth * (lying ? 8 : 18)}px"
	>
		{#if project}
			<!-- A band down the rows of a project. -->
			<span class="absolute inset-y-0 left-0 w-1 bg-project" aria-hidden="true"></span>
		{/if}
		{#if row.children > 0}
			<button
				type="button"
				class="tl-chevron"
				aria-expanded={!row.collapsed}
				aria-label={row.collapsed ? tt('tl.expand') : tt('tl.collapse')}
				onclick={ontoggle}
			>
				<ChevronRight
					size={14}
					strokeWidth={2.4}
					class="transition-transform duration-150 {row.collapsed ? '' : 'rotate-90'}"
					aria-hidden="true"
				/>
			</button>
		{:else}
			<span class="w-5 shrink-0 lying:w-3.5"></span>
		{/if}
		<StatusDot
			category={task.status_category}
			color={status?.color}
			label={status?.name}
			size={sub ? 12 : 14}
		/>
		<a
			href={taskPanel.href(task.ref)}
			class="flex min-w-0 flex-1 items-baseline gap-2 rounded-sm py-1 outline-offset-1"
			title={task.title}
		>
			{#if !compact}
				<TaskMark {task} done={over} tip={false} class="shrink-0" />
			{:else if project && !underProject}
				<ProjectMark {project} as="chip" class="self-center" />
			{/if}
			<span
				class="truncate {sub
					? 'text-[0.8125rem] lying:text-xs'
					: 'text-sm font-medium lying:text-[0.8125rem]'} {task.not_needed
					? 'text-muted line-through decoration-line-strong'
					: done
						? 'text-muted'
						: 'text-fg'}"
			>
				{task.title}
			</span>
		</a>
		{#if violation}
			<Tooltip text={tt(`tl.violation.${violation.kind}`, { ref: violation.ref })}>
				<span class="tl-flag text-danger-text" role="img" aria-label={tt('tl.legend.conflict')}>
					<TriangleAlert size={14} strokeWidth={2.2} aria-hidden="true" />
				</span>
			</Tooltip>
		{:else if task.not_needed}
			<NotNeeded reason={task.not_needed} />
		{:else if task.waiting_decisions.length && !compact}
			{const text = $derived(task.waiting_decisions.map(waitText).join(', '))}
			<Tooltip {text}>
				<span class="tl-flag text-accent-text" role="img" aria-label={text}>
					<CircleHelp size={14} strokeWidth={2.2} aria-hidden="true" />
				</span>
			</Tooltip>
		{:else if task.blocked && !compact}
			<Tooltip text={tt('tl.blocked')}>
				<span class="tl-flag text-subtle" role="img" aria-label={tt('tl.blocked')}>
					<Lock size={13} strokeWidth={2.2} aria-hidden="true" />
				</span>
			</Tooltip>
		{/if}
		{#if bar.afterTarget}
			<Tooltip text={done ? tt('tl.afterTargetDone') : tt('tl.afterTarget')}>
				<span class="tl-flag text-danger-text" role="img" aria-label={tt('tl.afterTarget')}>
					<Flag size={13} strokeWidth={2.4} aria-hidden="true" />
				</span>
			</Tooltip>
		{/if}
		{#if !compact}
			{#if task.assignees.length}
				<Assignees users={task.assignees} size="xs" tooltip />
			{:else}
				<span class="size-5 shrink-0"></span>
			{/if}
		{/if}
	</div>

	<div class="tl-track">
		{#if bar.kind === 'none'}
			{#if canEdit}
				<!-- A row without dates: click a day for the due date, drag for a period. -->
				<div
					class="tl-draw"
					role="button"
					tabindex="0"
					aria-label={tt('tl.schedule', { ref: task.ref })}
					data-bar={task.id}
					onpointermove={(e) => (ghost = e.pointerType === 'touch' ? null : trackDay(e))}
					onpointerleave={() => (ghost = null)}
					onpointerdown={(e) => onstart(e, 'draw')}
					onkeydown={(e) => onkey(e, 'draw')}
				>
					{#if ghost !== null}
						<span class="tl-ghost" style="left:{x(ghost) + dayWidth / 2}px">
							<span class="tl-diamond"></span>
							<span class="tl-ghost-label">
								{tt('tl.dueOn', { date: formatDate(dateOfDay(ghost)) })}
							</span>
						</span>
					{/if}
				</div>
			{/if}
		{:else}
			{#if bar.plannedMarker !== null}
				<!-- Where the start was planned: the gap to the bar is how late or early it began. -->
				{#if plannedCenter < left}
					<span class="tl-plan-link" style="left:{plannedCenter}px;width:{left - plannedCenter}px"
					></span>
				{/if}
				<span class="tl-plan-marker" style="left:{plannedCenter}px"></span>
			{/if}

			{#if bar.kind === 'due'}
				<button
					type="button"
					class={[
						'tl-due',
						{ 'tl-overdue': bar.overdue, 'tl-after': bar.afterTarget, 'tl-editable': canEdit }
					]}
					style="left:{dueCenter}px"
					aria-label={label}
					aria-describedby={canEdit ? 'tl-bar-help' : undefined}
					data-bar={task.id}
					onpointerdown={(e) => onstart(e, 'move')}
					onclick={onopen}
					onkeydown={(e) => onkey(e, 'move')}
					onpointerenter={(e) => onhover(e.currentTarget)}
					onpointerleave={() => onhover(null)}
				>
					<span class="tl-diamond"></span>
				</button>
			{:else}
				<button
					type="button"
					class={[
						`tl-bar tl-${bar.kind}`,
						{
							'tl-open': bar.openEnded,
							'tl-after': bar.afterTarget,
							'tl-editable': canEdit && bar.canMove,
							'tl-has-progress': progress !== null
						}
					]}
					style="left:{left}px;width:{width}px;height:{barHeight}px"
					aria-label={label}
					aria-describedby={canEdit && (bar.canMove || bar.canResizeEnd)
						? 'tl-bar-help'
						: undefined}
					data-bar={task.id}
					onpointerdown={(e) => {
						if (bar.canMove) onstart(e, 'move');
					}}
					onclick={onopen}
					onkeydown={(e) => onkey(e, bar.canMove ? 'move' : 'end')}
					onpointerenter={(e) => onhover(e.currentTarget)}
					onpointerleave={() => onhover(null)}
				>
					{#if progress !== null}
						<span class="tl-progress" style="width:{progress * 100}%"></span>
					{/if}
					{#if bar.kind === 'done' && wide}
						<Check size={sub ? 10 : 12} strokeWidth={3.2} class="tl-check" aria-hidden="true" />
					{/if}
				</button>
				<!-- Done late: a tick where it was due, if that day lies on the bar. -->
				{#if bar.late && bar.due !== null && bar.start !== null && bar.due >= bar.start}
					<span class="tl-late" style="left:{dueCenter}px;height:{barHeight + 6}px"></span>
				{/if}
				{#if overrunWidth > 0}
					<span class="tl-overrun" style="left:{left + width}px;width:{overrunWidth}px"></span>
				{/if}
				{#if canEdit && bar.canResizeStart && bar.start !== null}
					<span
						class="tl-handle tl-handle-start"
						style="left:{wide ? left : left - 8}px;height:{barHeight}px"
						role="slider"
						tabindex="0"
						aria-label={tt('tl.handle.start', { ref: task.ref })}
						aria-valuenow={bar.start}
						aria-valuetext={formatDate(dateOfDay(bar.start), 'medium')}
						data-handle="start"
						onpointerdown={(e) => onstart(e, 'start')}
						onkeydown={(e) => onkey(e, 'start')}
					></span>
				{/if}
				{#if canEdit && bar.canResizeEnd && bar.end !== null}
					<span
						class="tl-handle tl-handle-end"
						style="left:{wide ? left + width - 8 : left + width}px;height:{barHeight}px"
						role="slider"
						tabindex="0"
						aria-label={tt('tl.handle.end', { ref: task.ref })}
						aria-valuenow={bar.end}
						aria-valuetext={bar.due === null
							? tt('tl.bar.noDates')
							: formatDate(dateOfDay(bar.due), 'medium')}
						data-handle="end"
						onpointerdown={(e) => onstart(e, 'end')}
						onkeydown={(e) => onkey(e, 'end')}
					></span>
				{/if}
			{/if}
			{#if bar.afterTarget && bar.end !== null}
				<span
					class="tl-after-flag"
					style="left:{(bar.kind === 'due' ? dueCenter + 9 : left + width) +
						Math.max(overrunWidth, 0) +
						5}px"
				>
					<Flag size={12} strokeWidth={2.6} aria-hidden="true" />
				</span>
			{/if}
		{/if}
	</div>
</div>

<style>
	.tl-row {
		position: absolute;
		left: 0;
		display: flex;
		width: 100%;
		border-bottom: 1px solid color-mix(in srgb, var(--line) 55%, transparent);
	}
	.tl-row:hover .tl-cell,
	.tl-row:focus-within .tl-cell,
	.tl-active .tl-cell {
		background: linear-gradient(var(--hover), var(--hover)), var(--surface);
	}
	.tl-row:hover .tl-track,
	.tl-row:focus-within .tl-track,
	.tl-active .tl-track {
		background: var(--hover);
	}

	.tl-cell {
		position: sticky;
		left: 0;
		z-index: 20;
		display: flex;
		flex-shrink: 0;
		align-items: center;
		gap: 0.375rem;
		padding-right: 0.625rem;
		border-right: 1px solid var(--line);
		background: var(--surface);
	}
	.tl-chevron {
		display: inline-flex;
		width: 1.25rem;
		height: 1.25rem;
		flex-shrink: 0;
		align-items: center;
		justify-content: center;
		border-radius: var(--radius-xs);
		color: var(--subtle);
	}
	.tl-chevron:hover {
		background: var(--active);
		color: var(--fg);
	}
	.tl-flag {
		display: inline-flex;
		flex-shrink: 0;
	}

	.tl-track {
		position: relative;
		min-width: 0;
		flex: 1;
	}

	/* ── bars ── */
	.tl-not-needed .tl-track {
		opacity: 0.42;
		filter: grayscale(0.7);
	}
	.tl-bar {
		position: absolute;
		top: 50%;
		display: flex;
		align-items: center;
		justify-content: center;
		overflow: hidden;
		padding: 0;
		border-radius: 6px;
		transform: translateY(-50%);
		cursor: pointer;
		touch-action: pan-x pan-y;
		transition:
			box-shadow 120ms,
			filter 120ms;
	}
	.tl-sub .tl-bar {
		border-radius: 4.5px;
	}
	.tl-bar.tl-editable {
		cursor: grab;
	}
	.tl-bar:hover,
	.tl-active .tl-bar {
		filter: brightness(1.04) saturate(1.08);
		box-shadow: 0 2px 8px -2px color-mix(in srgb, var(--c) 55%, transparent);
	}
	.tl-active .tl-bar {
		cursor: grabbing;
	}
	.tl-bar:focus-visible,
	.tl-due:focus-visible,
	.tl-handle:focus-visible,
	.tl-draw:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}

	/* Planned: not started yet. Lighter, with a dashed outline. */
	.tl-planned {
		border: 1.5px dashed color-mix(in srgb, var(--c) 80%, var(--fg));
		background: color-mix(in srgb, var(--c) 15%, var(--surface));
	}
	.tl-planned .tl-progress {
		background: color-mix(in srgb, var(--c) 38%, var(--surface));
	}
	/* Running: solid, from the day it really started. */
	.tl-running {
		background: var(--c);
	}
	.tl-running.tl-has-progress {
		background: color-mix(in srgb, var(--c) 48%, var(--surface));
	}
	.tl-running .tl-progress {
		background: var(--c);
	}
	/* Done: solid and calm. */
	.tl-done {
		background: color-mix(in srgb, var(--c) 78%, var(--surface));
		color: var(--surface);
	}
	.tl-progress {
		position: absolute;
		inset: 0 auto 0 0;
	}
	.tl-bar :global(.tl-check) {
		position: relative;
	}
	/* No due date: the end is open. */
	.tl-open {
		-webkit-mask-image: linear-gradient(to right, #000 35%, rgb(0 0 0 / 0.15));
		mask-image: linear-gradient(to right, #000 35%, rgb(0 0 0 / 0.15));
	}
	.tl-planned.tl-open {
		border-right-color: transparent;
	}
	.tl-bar.tl-after {
		box-shadow:
			0 0 0 1.5px var(--surface),
			0 0 0 3px var(--danger);
	}

	.tl-overrun {
		position: absolute;
		top: 50%;
		height: 8px;
		margin-top: -4px;
		border-radius: 0 4px 4px 0;
		background: repeating-linear-gradient(
			-45deg,
			var(--danger) 0 3px,
			color-mix(in srgb, var(--danger) 30%, var(--surface)) 3px 6px
		);
		pointer-events: none;
	}
	.tl-late {
		position: absolute;
		top: 50%;
		width: 2px;
		margin-left: -1px;
		border-radius: 1px;
		background: var(--danger);
		transform: translateY(-50%);
		pointer-events: none;
	}
	.tl-after-flag {
		position: absolute;
		top: 50%;
		display: inline-flex;
		color: var(--danger);
		transform: translateY(-50%);
		pointer-events: none;
	}

	/* ── markers ── */
	.tl-diamond {
		display: block;
		width: 11px;
		height: 11px;
		border-radius: 2.5px;
		background: var(--c);
		transform: rotate(45deg);
	}
	.tl-due {
		position: absolute;
		top: 50%;
		display: flex;
		width: 22px;
		height: 22px;
		align-items: center;
		justify-content: center;
		padding: 0;
		border-radius: 6px;
		transform: translate(-50%, -50%);
		cursor: pointer;
		touch-action: pan-x pan-y;
	}
	.tl-due.tl-editable {
		cursor: grab;
	}
	.tl-due .tl-diamond {
		box-shadow: 0 0 0 2px var(--surface);
		transition: transform 120ms;
	}
	.tl-due:hover .tl-diamond,
	.tl-active .tl-due .tl-diamond {
		transform: rotate(45deg) scale(1.18);
	}
	.tl-due.tl-overdue .tl-diamond {
		background: var(--danger);
	}
	.tl-due.tl-after .tl-diamond {
		box-shadow:
			0 0 0 2px var(--surface),
			0 0 0 3.5px var(--danger);
	}

	.tl-plan-marker {
		position: absolute;
		top: 50%;
		width: 8px;
		height: 8px;
		margin: -4px 0 0 -4px;
		border: 1.5px solid color-mix(in srgb, var(--fg) 42%, var(--surface));
		border-radius: 2px;
		background: var(--surface);
		transform: rotate(45deg);
		pointer-events: none;
		z-index: 1;
	}
	.tl-plan-link {
		position: absolute;
		top: 50%;
		height: 0;
		border-top: 1.5px dotted color-mix(in srgb, var(--fg) 38%, var(--surface));
		pointer-events: none;
	}

	/* ── handles ── */
	.tl-handle {
		position: absolute;
		top: 50%;
		z-index: 2;
		width: 8px;
		border-radius: 4px;
		transform: translateY(-50%);
		cursor: ew-resize;
		touch-action: pan-x pan-y;
	}
	.tl-handle::after {
		position: absolute;
		top: 25%;
		bottom: 25%;
		left: 3px;
		width: 2px;
		border-radius: 1px;
		background: color-mix(in srgb, var(--fg) 70%, transparent);
		content: '';
		opacity: 0;
		transition: opacity 120ms;
	}
	.tl-row:hover .tl-handle::after,
	.tl-active .tl-handle::after,
	.tl-handle:focus-visible::after {
		opacity: 1;
	}

	/* ── a row without dates ── */
	.tl-draw {
		position: absolute;
		inset: 0;
		cursor: crosshair;
		outline-offset: -3px !important;
		border-radius: 6px;
	}
	.tl-ghost {
		position: absolute;
		top: 50%;
		display: flex;
		align-items: center;
		gap: 8px;
		transform: translate(-5.5px, -50%);
		pointer-events: none;
		white-space: nowrap;
	}
	.tl-ghost .tl-diamond {
		flex-shrink: 0;
		border: 1.5px dashed color-mix(in srgb, var(--c) 80%, var(--fg));
		background: color-mix(in srgb, var(--c) 15%, var(--surface));
	}
	.tl-ghost-label {
		padding: 1px 6px;
		border-radius: 999px;
		background: var(--sunken);
		color: var(--muted);
		font-size: 0.6875rem;
		font-weight: 500;
	}
</style>
