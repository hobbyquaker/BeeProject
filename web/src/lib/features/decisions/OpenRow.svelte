<script lang="ts">
	/** An open decision in the overview: the question, a glance at the options, its task. */
	import { ArrowRight } from '@lucide/svelte';
	import type { ProjectDecision } from '$lib/api';
	import { Assignees, Badge, PriorityIcon, TaskRef } from '$lib/components/ui';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { useCurrency } from './currency';
	import { priceMarks, splitCover } from './logic';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';
	import NotNeeded from './NotNeeded.svelte';

	interface Props {
		entry: ProjectDecision;
		/** Where the row leads: the review at this question, or the task for those who only read. */
		href: string;
		canEdit: boolean;
	}
	let { entry, href, canEdit }: Props = $props();

	const SHOWN = 5;
	const d = $derived(entry.decision);
	const task = $derived(entry.task);
	const currency = useCurrency();
	const marks = $derived(priceMarks(d.options));
	const options = $derived(
		d.options.map((o) => ({
			id: o.id,
			title: o.title,
			cover: splitCover(o.description).cover,
			price: o.price_cents,
			cheapest: marks.get(o.id)?.cheapest ?? false
		}))
	);
	const shown = $derived(options.length > SHOWN + 1 ? options.slice(0, SHOWN) : options);
</script>

<article
	class="group relative flex items-center gap-4 rounded-xl border border-line bg-surface p-4 shadow-xs transition-[border-color,box-shadow,transform] duration-200 hover:-translate-y-px hover:border-line-strong hover:shadow-md sm:px-5"
>
	<div class="flex min-w-0 flex-1 flex-col gap-3">
		<h3
			class="text-base leading-6 font-semibold tracking-tight text-pretty [overflow-wrap:anywhere]"
		>
			<a
				{href}
				class="text-fg outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:outline-2 focus-visible:after:outline-offset-2 focus-visible:after:outline-ring"
			>
				{#if canEdit}<span class="sr-only">{t('view.reviewThis', { question: '' })}</span>{/if}
				{d.question}
			</a>
		</h3>
		<ul class="flex flex-wrap gap-1.5">
			{#each shown as o (o.id)}
				<li
					class="inline-flex h-8 max-w-full items-center gap-2 overflow-hidden rounded-md border border-line bg-sunken pr-2.5 text-[0.8125rem] text-fg {o.cover
						? ''
						: 'pl-2.5'}"
				>
					{#if o.cover}
						<img
							src={o.cover.src}
							alt=""
							class="h-full w-10 shrink-0 object-cover"
							loading="lazy"
							decoding="async"
							referrerpolicy="no-referrer"
						/>
					{/if}
					<span class="truncate">{o.title}</span>
					{#if o.price !== null}
						<span
							class="shrink-0 tabular {o.cheapest
								? 'font-semibold text-accent-text'
								: 'text-muted'}"
						>
							{formatMoney(o.price, currency(), { whole: true })}
							{#if o.cheapest}<span class="sr-only">({t('price.cheapest')})</span>{/if}
						</span>
					{/if}
				</li>
			{:else}
				<li><Badge tone="warning">{t('view.noOptions')}</Badge></li>
			{/each}
			{#if shown.length < options.length}
				<li class="inline-flex h-8 items-center px-1 text-[0.8125rem] text-muted tabular">
					+{options.length - shown.length}
				</li>
			{/if}
		</ul>
		<div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-[0.8125rem] text-muted">
			<PriorityIcon priority={entry.effective_priority} size={14} />
			<a
				href={taskPanel.href(task.ref)}
				class="relative z-10 inline-flex min-w-0 items-center gap-2 rounded-xs hover:text-fg hover:underline"
			>
				<TaskRef ref={task.ref} done={task.status_category === 'done'} />
				<span class="min-w-0"><TaskTitle {task} parentClass="" /></span>
			</a>
			{#if task.not_needed}<NotNeeded reason={task.not_needed} class="relative z-10" />{/if}
			{#if task.status_category === 'done'}
				<Badge size="sm" tone="success">{t('view.taskDone')}</Badge>
			{/if}
		</div>
	</div>
	<div class="relative z-10 flex shrink-0 items-center phone:self-start">
		<Assignees users={task.assignees} size="md" tooltip />
	</div>
	{#if canEdit}
		<ArrowRight
			size={18}
			class="shrink-0 text-subtle transition-[transform,color] duration-200 group-hover:translate-x-0.5 group-hover:text-accent-text phone:hidden"
			aria-hidden="true"
		/>
	{/if}
</article>
