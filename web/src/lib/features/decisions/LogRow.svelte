<script lang="ts">
	/** An entry of the decision log: what was asked, what was chosen, why, by whom and when. */
	import { Check, Ellipsis, PanelRight, RotateCcw } from '@lucide/svelte';
	import type { ProjectDecision } from '$lib/api';
	import { Avatar, IconButton, Menu, MenuItem, TaskRef, Tooltip } from '$lib/components/ui';
	import { Markdown } from '$lib/features/markdown';
	import { formatDateTime, formatMoney, formatRelative } from '$lib/i18n/index.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { useCurrency } from './currency';
	import { chosenOption, splitCover } from './logic';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';

	interface Props {
		entry: ProjectDecision;
		canEdit: boolean;
		onreopen: () => void;
	}
	let { entry, canEdit, onreopen }: Props = $props();

	const d = $derived(entry.decision);
	const task = $derived(entry.task);
	const currency = useCurrency();
	const chosen = $derived(chosenOption(d));
	const cover = $derived(splitCover(chosen?.description).cover);
	const others = $derived(d.options.filter((o) => o.id !== d.chosen_option_id));
</script>

<article class="flex items-start gap-3.5 px-4 py-4 sm:px-5">
	{#if cover}
		<img
			src={cover.src}
			alt=""
			class="size-14 shrink-0 rounded-lg bg-sunken object-cover"
			loading="lazy"
			decoding="async"
			referrerpolicy="no-referrer"
		/>
	{:else}
		<span
			class="mt-0.5 inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-success-soft text-success-text"
			aria-hidden="true"
		>
			<Check size={15} strokeWidth={3} />
		</span>
	{/if}
	<div class="flex min-w-0 flex-1 flex-col gap-1">
		<p class="text-[0.8125rem] leading-5 [overflow-wrap:anywhere] text-muted">{d.question}</p>
		<h3 class="text-[0.9375rem] leading-6 [overflow-wrap:anywhere] text-fg">
			<span class="font-semibold">{chosen?.title}</span>
			{#if chosen && chosen.price_cents !== null}
				<span class="font-semibold text-muted tabular" data-price>
					· {formatMoney(chosen.price_cents, currency(), { whole: true })}
				</span>
			{/if}
			{#if others.length > 0}
				<span class="text-[0.8125rem] font-normal text-subtle">
					{t('decision.insteadOf', { list: others.map((o) => o.title).join(', ') })}
				</span>
			{/if}
		</h3>
		{#if d.rationale}
			<div class="my-1 border-l-2 border-accent/60 pl-3">
				<Markdown source={d.rationale} size="sm" />
			</div>
		{/if}
		<div
			class="mt-1 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5 text-[0.8125rem] text-muted"
		>
			{#if d.decided_by && d.decided_at}
				<span class="inline-flex items-center gap-1.5">
					<Avatar user={d.decided_by} size="xs" />
					{d.decided_by.name},
					<Tooltip text={formatDateTime(d.decided_at)}>
						<time datetime={d.decided_at}>{formatRelative(d.decided_at)}</time>
					</Tooltip>
				</span>
			{/if}
			<a
				href={taskPanel.href(task.ref)}
				class="inline-flex min-w-0 items-center gap-2 rounded-xs hover:text-fg hover:underline"
			>
				<TaskRef ref={task.ref} />
				<span class="min-w-0"><TaskTitle {task} parentClass="" /></span>
			</a>
		</div>
	</div>
	{#if canEdit}
		<Menu align="end">
			{#snippet trigger(props)}
				<IconButton
					{...props}
					icon={Ellipsis}
					size="sm"
					label={t('decision.actions')}
					class="-mt-0.5 -mr-1.5"
				/>
			{/snippet}
			<MenuItem icon={RotateCcw} onselect={onreopen}>{t('decision.reopen')}</MenuItem>
			<MenuItem icon={PanelRight} href={taskPanel.href(task.ref)}>
				{t('decision.show')}
			</MenuItem>
		</Menu>
	{/if}
</article>
