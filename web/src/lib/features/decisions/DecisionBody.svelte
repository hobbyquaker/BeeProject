<script lang="ts">
	/**
	 * What belongs to a decision below its question: background, options to pick from (with
	 * adding, editing and sorting in place), and the bar with the reason and the "decide" button.
	 */
	import { Ellipsis, GripVertical, Pencil, Plus, Trash2 } from '@lucide/svelte';
	import { onDestroy, tick, untrack } from 'svelte';
	import { flip } from 'svelte/animate';
	import { cubicOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { slide } from 'svelte/transition';
	import type { Decision, DecisionOption, Id } from '$lib/api';
	import {
		Button,
		confirm,
		FormActions,
		IconButton,
		Menu,
		MenuItem,
		Textarea
	} from '$lib/components/ui';
	import { Markdown } from '$lib/features/markdown';
	import { t as core } from '$lib/i18n/index.svelte';
	import type { TaskDecisionList } from './decisions.svelte';
	import { hasFormDraft, newOptionField, optionField } from './drafts';
	import { formKeys } from './escape';
	import { MAX_OPTIONS, textOrNull } from './logic';
	import { t } from './messages';
	import { waitingTasks } from './need';
	import OptionCard from './OptionCard.svelte';
	import OptionForm from './OptionForm.svelte';
	import OptionTasks from './OptionTasks.svelte';

	interface Props {
		list: TaskDecisionList;
		decision: Decision;
		projectId: Id;
		canEdit: boolean;
		ondecided?: () => void;
	}
	let { list, decision, projectId, canEdit, ondecided }: Props = $props();

	const uid = $props.id();
	const isDecided = $derived(decision.state === 'decided');
	let choice = $state<Id | null>(null);
	/** The pick, unless its option is gone meanwhile. */
	const picked = $derived(
		decision.options.some((o) => o.id === choice) ? choice : decision.chosen_option_id
	);
	let editingReason = $state(false);
	let reason = $state<string | null>(null);
	const reasonText = $derived(reason ?? decision.rationale ?? '');
	const deciding = $derived(
		canEdit && picked !== null && (picked !== decision.chosen_option_id || editingReason)
	);
	let saving = $state(false);
	// An option somebody was writing is open again where they left it.
	const drafted = (field: string) =>
		untrack(() => canEdit && hasFormDraft(decision.task_id, field));
	let adding = $state(untrack(() => drafted(newOptionField(decision.id))));
	let editing = $state<Id | null>(
		untrack(() => decision.options.find((o) => drafted(optionField(o.id)))?.id ?? null)
	);
	let grid = $state<HTMLElement>();
	const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);

	function reset() {
		choice = null;
		reason = null;
		editingReason = false;
	}

	async function decide() {
		if (picked === null || saving) return;
		saving = true;
		const ok = await list.decide(decision.id, picked, textOrNull(reasonText));
		saving = false;
		if (!ok) return;
		reset();
		ondecided?.();
	}

	async function removeOption(option: DecisionOption) {
		const sure = await confirm({
			title: t('option.deleteTitle', { title: option.title }),
			body:
				[
					option.description && t('option.deleteBody'),
					option.tasks.length && t('need.deleteOption', { count: option.tasks.length })
				]
					.filter(Boolean)
					.join(' ') || undefined,
			confirmLabel: core('common.delete'),
			danger: true
		});
		if (sure) await list.removeOption(option.id);
	}

	// ---- Order -----------------------------------------------------------------------------

	let dragged = $state<Id | null>(null);
	let said = $state('');
	let moved = false;
	let lastMove = 0;
	let stopDrag: (() => void) | null = null;
	let saveTimer: ReturnType<typeof setTimeout> | undefined;
	const FLIP_MS = 220;

	function grab(e: PointerEvent, id: Id) {
		if (e.button !== 0) return;
		e.preventDefault();
		dragged = id;
		moved = false;
		// On the window: sorting moves the handle in the page, which would end a pointer capture.
		window.addEventListener('pointermove', drag);
		window.addEventListener('pointerup', drop);
		window.addEventListener('pointercancel', drop);
		stopDrag = () => {
			window.removeEventListener('pointermove', drag);
			window.removeEventListener('pointerup', drop);
			window.removeEventListener('pointercancel', drop);
			stopDrag = null;
			dragged = null;
		};
	}
	function drag(e: PointerEvent) {
		// While the cards are still sliding, the one under the pointer is about to leave.
		if (performance.now() - lastMove < ms(FLIP_MS)) return;
		const cell = document
			.elementsFromPoint(e.clientX, e.clientY)
			.map((el) => el.closest<HTMLElement>('[data-option-id]'))
			.find((el) => el && grid?.contains(el));
		const over = Number(cell?.dataset.optionId);
		const from = decision.options.findIndex((o) => o.id === dragged);
		const to = decision.options.findIndex((o) => o.id === over);
		if (from < 0 || to < 0 || from === to) return;
		lastMove = performance.now();
		moved = true;
		list.arrange(decision, from, to);
	}
	function drop() {
		stopDrag?.();
		if (moved) void list.saveOrder(decision.id);
	}

	async function onhandlekey(e: KeyboardEvent, option: DecisionOption, index: number) {
		const by = { ArrowUp: -1, ArrowLeft: -1, ArrowDown: 1, ArrowRight: 1 }[e.key];
		const to = index + (by ?? 0);
		if (!by || to < 0 || to >= decision.options.length) return;
		e.preventDefault();
		const id = decision.id;
		list.arrange(decision, index, to);
		said = t('option.moved', { title: option.title, n: to + 1, count: decision.options.length });
		clearTimeout(saveTimer);
		saveTimer = setTimeout(() => {
			saveTimer = undefined;
			void list.saveOrder(id);
		}, 400);
		await tick();
		grid?.querySelector<HTMLElement>(`[data-option-id="${option.id}"] [data-handle]`)?.focus();
	}

	onDestroy(() => {
		stopDrag?.();
		if (saveTimer === undefined) return;
		clearTimeout(saveTimer);
		void list.saveOrder(decision.id);
	});
</script>

<div class="@container flex flex-col gap-3">
	{#if decision.context}
		<Markdown source={decision.context} size="sm" />
	{/if}

	{#if decision.options.length === 0 && !adding}
		<p class="text-[0.8125rem] text-muted">
			{canEdit ? t('option.noneEdit') : t('option.none')}
		</p>
	{/if}

	<div
		bind:this={grid}
		role={canEdit ? 'radiogroup' : 'list'}
		aria-label={canEdit ? `${t('decision.pick')}: ${decision.question}` : undefined}
		class="grid gap-2.5 @md:grid-cols-2 {decision.options.length % 3 === 0
			? '@3xl:grid-cols-3'
			: ''}"
	>
		{#each decision.options as option, i (option.id)}
			<div
				data-option-id={option.id}
				role={canEdit ? undefined : 'listitem'}
				class="min-w-0 transition-[transform,opacity] {editing === option.id ? 'col-span-full' : ''}
					{dragged === option.id ? 'z-10 scale-[1.02] opacity-80' : ''}"
				animate:flip={{ duration: ms(FLIP_MS), easing: cubicOut }}
			>
				{#if editing === option.id}
					<OptionForm
						{projectId}
						taskId={decision.task_id}
						decisionId={decision.id}
						{option}
						onsave={(data) => list.updateOption(option.id, data)}
						onclose={() => (editing = null)}
					/>
				{:else}
					<OptionCard
						{option}
						index={i}
						group="{uid}-options"
						among={decision.options}
						picked={picked === option.id}
						chosen={decision.chosen_option_id === option.id}
						muted={isDecided}
						disabled={saving}
						onpick={canEdit ? () => (choice = option.id) : undefined}
						actions={canEdit ? tools : undefined}
						footer={option.tasks.length || canEdit ? dependents : undefined}
					/>
				{/if}
				{#snippet dependents()}
					<OptionTasks {decision} {option} {projectId} {canEdit} onchange={() => list.reload()} />
				{/snippet}
				{#snippet tools()}
					{#if decision.options.length > 1}
						<IconButton
							icon={GripVertical}
							size="sm"
							tooltip={false}
							label={t('option.move', { title: option.title })}
							class="cursor-grab touch-none text-subtle opacity-0 transition-opacity group-focus-within/option:opacity-100 group-hover/option:opacity-100 active:cursor-grabbing touch:opacity-100"
							data-handle
							onpointerdown={(e: PointerEvent) => grab(e, option.id)}
							onkeydown={(e: KeyboardEvent) => onhandlekey(e, option, i)}
						/>
					{/if}
					<Menu align="end">
						{#snippet trigger(props)}
							<IconButton
								{...props}
								icon={Ellipsis}
								size="sm"
								label={t('option.actions', { title: option.title })}
							/>
						{/snippet}
						<MenuItem icon={Pencil} onselect={() => (editing = option.id)}>
							{t('option.edit')}
						</MenuItem>
						{#if option.id !== decision.chosen_option_id}
							<MenuItem icon={Trash2} danger onselect={() => removeOption(option)}>
								{t('option.delete')}
							</MenuItem>
						{/if}
					</Menu>
				{/snippet}
			</div>
		{/each}
	</div>
	<p class="sr-only" aria-live="polite">{said}</p>

	{#if waitingTasks(decision).length}
		<OptionTasks {decision} {projectId} {canEdit} onchange={() => list.reload()} />
	{/if}

	{#if canEdit}
		{#if adding}
			<OptionForm
				{projectId}
				taskId={decision.task_id}
				decisionId={decision.id}
				onsave={(data) => list.addOption(decision.id, data)}
				onclose={() => (adding = false)}
			/>
		{:else if decision.options.length < MAX_OPTIONS && !deciding}
			<div>
				<Button size="sm" variant="ghost" icon={Plus} onclick={() => (adding = true)}>
					{t('option.add')}
				</Button>
			</div>
		{/if}
	{/if}

	{#if deciding}
		<div
			class="flex flex-col gap-3"
			transition:slide={{ duration: ms(200), easing: cubicOut }}
			{@attach formKeys({ escape: reset, submit: () => void decide() })}
		>
			<Textarea
				value={reasonText}
				oninput={(e: Event) => (reason = (e.currentTarget as HTMLTextAreaElement).value)}
				label={t('decision.rationale')}
				optional
				rows={2}
				placeholder={t('decision.rationalePlaceholder')}
			/>
			<FormActions
				submit={!isDecided
					? t('decision.decide')
					: picked !== decision.chosen_option_id
						? t('decision.change')
						: t('decision.saveRationale')}
				busy={saving}
				onsubmit={() => void decide()}
				oncancel={reset}
			/>
		</div>
	{:else if decision.rationale && isDecided}
		<div class="rounded-lg bg-sunken px-3 py-2.5">
			<div class="mb-0.5 flex items-center justify-between gap-2">
				<h5 class="text-xs font-semibold text-muted">{t('decision.rationale')}</h5>
				{#if canEdit}
					<IconButton
						icon={Pencil}
						size="sm"
						label={t('decision.editRationale')}
						class="-my-1 -mr-1.5"
						onclick={() => (editingReason = true)}
					/>
				{/if}
			</div>
			<Markdown source={decision.rationale} size="sm" />
		</div>
	{:else if isDecided && canEdit}
		<div>
			<Button size="sm" variant="ghost" icon={Pencil} onclick={() => (editingReason = true)}>
				{t('decision.addRationale')}
			</Button>
		</div>
	{/if}
</div>
