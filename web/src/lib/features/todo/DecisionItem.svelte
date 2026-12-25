<script lang="ts">
	/** An open decision that holds tasks up: taking it is the next step. Leads to it on its task. */
	import { ArrowRight, CircleHelp } from '@lucide/svelte';
	import type { TodoDecision } from '$lib/api';
	import { PriorityIcon } from '$lib/components/ui';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { t } from './messages';

	let { entry }: { entry: TodoDecision } = $props();
	const SHOWN = 4;
	const options = $derived(entry.decision.options);
</script>

<article
	class="group relative flex items-start gap-3 rounded-xl border border-accent/45 bg-surface py-3 pr-3 pl-3.5 shadow-xs transition-[border-color,box-shadow] duration-200 hover:border-accent hover:shadow-sm sm:pl-4"
	data-todo-decision
>
	<CircleHelp size={20} class="mt-px shrink-0 text-accent-text" aria-hidden="true" />
	<div class="min-w-0 flex-1">
		<h3 class="text-[0.9375rem] leading-6 font-semibold text-pretty [overflow-wrap:anywhere]">
			<a
				href={taskPanel.href(entry.task.ref, 'decisions')}
				data-todo-link
				class="text-fg outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:outline-2 focus-visible:after:outline-offset-2 focus-visible:after:outline-ring"
			>
				{entry.decision.question}
			</a>
		</h3>
		{#if options.length}
			<ul class="mt-1.5 flex flex-wrap gap-1.5">
				{#each options.slice(0, SHOWN) as o (o.id)}
					<li
						class="inline-flex h-6 max-w-full items-center rounded-md border border-dashed border-line-strong px-2 text-xs text-fg"
					>
						<span class="truncate">{o.title}</span>
					</li>
				{/each}
				{#if options.length > SHOWN}
					<li class="inline-flex h-6 items-center text-xs text-muted tabular">
						+{options.length - SHOWN}
					</li>
				{/if}
			</ul>
		{/if}
		<p class="mt-1.5 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted">
			<PriorityIcon priority={entry.effective_priority} size={14} />
			<span>{t('decide.waiting', { count: entry.waiting_count })}</span>
			<TaskMark task={entry.task} tip={false} />
			<span class="min-w-0">
				<TaskTitle task={entry.task} parent={entry.parent} parentClass="" />
			</span>
		</p>
	</div>
	<ArrowRight
		size={18}
		class="shrink-0 self-center text-subtle transition-[transform,color] duration-200 group-hover:translate-x-0.5 group-hover:text-accent-text"
		aria-hidden="true"
	/>
</article>
