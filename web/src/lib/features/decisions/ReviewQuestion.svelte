<script lang="ts">
	/** One question of the review: where it comes from, the options as large cards, the reason. */
	import { Info, Plus } from '@lucide/svelte';
	import { Avatar, Button, Input, PriorityIcon, TaskRef, Textarea } from '$lib/components/ui';
	import { Markdown } from '$lib/features/markdown';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { formKeys } from './escape';
	import { chosenOption, MAX_OPTIONS, MAX_TITLE } from './logic';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';
	import OptionCard from './OptionCard.svelte';
	import type { Review, ReviewStep } from './review.svelte';

	interface Props {
		review: Review;
		step: ReviewStep;
		reason?: HTMLTextAreaElement | null;
		onaddoption: (title: string) => Promise<boolean>;
	}
	let { review, step: live, reason = $bindable(null), onaddoption }: Props = $props();

	const uid = $props.id();
	// The question that leaves keeps its own content while it fades: `live` is already the next.
	// svelte-ignore state_referenced_locally
	const id = live.entry.decision.id;
	// svelte-ignore state_referenced_locally
	let last = live;
	const step = $derived.by(() => {
		if (live?.entry.decision.id === id) last = live;
		return last;
	});
	const decision = $derived(step.entry.decision);
	const task = $derived(step.entry.task);
	const options = $derived(decision.options);
	/** Two or four side by side in pairs, three and more in threes. */
	const columns = $derived(
		options.length === 1
			? 'max-w-xl'
			: options.length === 2 || options.length === 4
				? 'sm:grid-cols-2'
				: 'sm:grid-cols-2 lg:grid-cols-3'
	);

	let idea = $state('');
	let adding = $state(false);
	let field = $state<HTMLInputElement | null>(null);
	async function add() {
		if (!idea.trim() || adding) return;
		adding = true;
		if (await onaddoption(idea.trim())) idea = '';
		adding = false;
	}
	/** Escape in a text field leads back to the options and does not end the review. */
	const toOptions = () =>
		document.querySelector<HTMLElement>(`[data-review="${uid}"] input[type=radio]`)?.focus();
</script>

<article class="mx-auto flex w-full max-w-5xl flex-col gap-6" data-review={uid}>
	<header class="flex flex-col gap-3">
		<a
			href={taskPanel.href(task.ref)}
			class="group/task flex max-w-full items-center gap-2 self-start rounded-md text-sm text-muted hover:text-fg"
		>
			<PriorityIcon priority={step.entry.effective_priority} size={15} />
			<TaskRef ref={task.ref} />
			<span class="min-w-0 group-hover/task:underline"><TaskTitle {task} parentClass="" /></span>
			{#if task.assignee}<Avatar user={task.assignee} size="xs" />{/if}
		</a>
		<h2
			id="{uid}-q"
			class="text-2xl leading-tight font-semibold tracking-tight text-balance [overflow-wrap:anywhere] text-fg sm:text-[2rem]"
		>
			{decision.question}
		</h2>
		{#if decision.context}<Markdown source={decision.context} class="text-muted" />{/if}
		{#if step.state === 'elsewhere'}
			<p
				class="flex items-center gap-2 self-start rounded-lg bg-info-soft px-3 py-2 text-sm text-info-text"
				role="status"
			>
				<Info size={16} class="shrink-0" aria-hidden="true" />
				{t('review.elsewhere', {
					name: decision.decided_by?.name ?? '',
					title: chosenOption(decision)?.title ?? ''
				})}
			</p>
		{/if}
	</header>

	{#if options.length > 0}
		<div
			role="radiogroup"
			aria-labelledby="{uid}-q"
			class="grid gap-3 sm:gap-4 {columns} {review.confirmed ? 'pointer-events-none' : ''}"
		>
			{#each options as option, i (option.id)}
				<div
					class="min-w-0 transition-[transform,opacity] duration-300 ease-out {review.confirmed &&
					step.picked !== option.id
						? 'scale-[0.98] opacity-40'
						: ''}"
				>
					<OptionCard
						{option}
						index={i}
						group="{uid}-options"
						among={options}
						size="lg"
						picked={step.picked === option.id}
						onpick={() => review.pick(option.id)}
					/>
				</div>
			{/each}
		</div>
	{:else}
		<p class="rounded-xl border border-dashed border-line-strong px-4 py-3 text-sm text-muted">
			{t('option.none')}
			{t('review.noOptionsHint')}
		</p>
	{/if}

	<div class="flex flex-col gap-4 sm:flex-row sm:items-start">
		{#if options.length > 0}
			<div class="min-w-0 flex-[2]" {@attach formKeys({ escape: toOptions })}>
				<Textarea
					bind:ref={reason}
					value={step.rationale}
					oninput={(e: Event) =>
						review.setRationale((e.currentTarget as HTMLTextAreaElement).value)}
					aria-label={t('decision.rationale')}
					placeholder={t('decision.rationalePlaceholder')}
					rows={1}
				/>
			</div>
		{/if}
		{#if options.length < MAX_OPTIONS}
			<form
				class="flex min-w-0 flex-1 items-start gap-2"
				onsubmit={(e) => {
					e.preventDefault();
					void add();
				}}
				{@attach formKeys({ escape: toOptions })}
			>
				<Input
					bind:ref={field}
					bind:value={idea}
					icon={Plus}
					class="min-w-0 flex-1"
					inputClass="sm:!h-[2.5625rem]"
					aria-label={t('review.addOption')}
					placeholder={options.length ? t('review.addPlaceholder') : t('review.firstPlaceholder')}
					maxlength={MAX_TITLE}
					data-autofocus={options.length === 0 ? '' : undefined}
				/>
				{#if idea.trim()}
					<Button type="submit" loading={adding}>{t('review.addOption')}</Button>
				{/if}
			</form>
		{/if}
	</div>
</article>
