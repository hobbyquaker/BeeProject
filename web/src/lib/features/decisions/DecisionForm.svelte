<script lang="ts">
	/** Write down a new decision: the question, its options, and some background if needed. */
	import { ImagePlus, Plus, TextQuote, X } from '@lucide/svelte';
	import { onMount, tick } from 'svelte';
	import type { DecisionCreate, Id } from '$lib/api';
	import { Button, confirm, FormActions, IconButton, Input } from '$lib/components/ui';
	import { createUploader, MarkdownEditor } from '$lib/features/markdown';
	import { parseMoney } from '$lib/i18n/index.svelte';
	import { draftOf, dropDraft, emptyDraft, isEmptyDraft, keepDraft } from './drafts';
	import { formKeys } from './escape';
	import { useCurrency } from './currency';
	import { MAX_OPTIONS, MAX_TITLE, readPrice, textOrNull } from './logic';
	import { t } from './messages';
	import PriceField from './PriceField.svelte';

	interface Props {
		taskId: Id;
		projectId: Id;
		onsave: (data: DecisionCreate) => Promise<unknown>;
		onclose: () => void;
	}
	let { taskId, projectId, onsave, onclose }: Props = $props();

	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	const owner = taskId;
	// svelte-ignore state_referenced_locally
	const upload = createUploader(projectId);
	const kept = draftOf(owner);
	const draft = $state(kept ?? emptyDraft());
	let nextKey = Math.max(0, ...draft.options.map((o) => o.key)) + 1;
	let uploads = $state<Record<string, boolean>>({});
	const uploading = $derived(Object.values(uploads).some(Boolean));
	let saving = $state(false);
	let missing = $state(false);
	let question = $state<HTMLInputElement | null>(null);
	let root = $state<HTMLElement>();
	let closed = false;
	const currency = useCurrency();
	/** What is wrong with the price of an option, by its key. */
	let priceErrors = $state<Record<number, 'invalid' | 'tooHigh' | null>>({});

	onMount(() => {
		// A kept draft shows itself without taking the focus.
		if (kept) return;
		question?.focus();
		root?.scrollIntoView?.({ block: 'nearest' });
	});
	$effect(() => {
		const now = $state.snapshot(draft);
		// A text with an upload under way means nothing later.
		if (!closed && !uploading) keepDraft(owner, now);
	});

	function finish() {
		closed = true;
		dropDraft(owner);
		onclose();
	}

	async function save() {
		if (uploading || saving) return;
		if (!draft.question.trim()) {
			missing = true;
			question?.focus();
			return;
		}
		const rows = draft.options.filter(
			(o) => o.title.trim() || o.description.trim() || o.price.trim()
		);
		const prices = rows.map((o) => readPrice(o.price, parseMoney, currency()));
		priceErrors = Object.fromEntries(
			rows.map((o, i) => [o.key, prices[i].ok ? null : prices[i].error])
		);
		const wrong = prices.findIndex((p) => !p.ok);
		if (wrong >= 0) {
			await tick();
			root?.querySelector<HTMLElement>(`[data-row="${rows[wrong].key}"] [aria-invalid]`)?.focus();
			return;
		}
		saving = true;
		const ok = await onsave({
			question: draft.question.trim(),
			context: textOrNull(draft.context),
			options: rows.map((o, i) => ({
				title: o.title.trim() || t('form.optionN', { n: i + 1 }),
				description: textOrNull(o.description),
				price_cents: prices[i].ok ? prices[i].cents : null
			}))
		});
		saving = false;
		if (ok) finish();
	}

	async function cancel() {
		if (
			!isEmptyDraft(draft) &&
			!(await confirm({
				title: t('form.discard'),
				confirmLabel: t('form.discardConfirm'),
				danger: true
			}))
		)
			return;
		finish();
	}

	const inputs = () => [...(root?.querySelectorAll<HTMLInputElement>('input[data-option]') ?? [])];

	async function addRow(focus = true) {
		if (draft.options.length >= MAX_OPTIONS) return;
		draft.options.push({ key: nextKey++, title: '', description: '', price: '', details: false });
		await tick();
		if (focus) inputs().at(-1)?.focus();
	}

	/** Enter goes from field to field and makes a new one at the end. */
	function onenter(e: KeyboardEvent, at: number) {
		if (e.key !== 'Enter' || e.isComposing || e.ctrlKey || e.metaKey) return;
		e.preventDefault();
		if (at + 1 < draft.options.length) inputs()[at + 1]?.focus();
		else if (at < 0 || draft.options[at].title.trim()) void addRow();
	}
</script>

<section
	bind:this={root}
	class="flex animate-fade-in flex-col gap-4 rounded-xl border border-line-strong bg-surface p-4 shadow-sm"
	aria-labelledby="{uid}-title"
	{@attach formKeys({ escape: () => void cancel(), submit: () => void save() })}
>
	<h4 id="{uid}-title" class="text-sm font-semibold text-fg">{t('form.newTitle')}</h4>
	<Input
		bind:ref={question}
		bind:value={draft.question}
		label={t('form.question')}
		placeholder={t('form.questionPlaceholder')}
		error={missing && !draft.question.trim() ? t('form.needQuestion') : null}
		maxlength={MAX_TITLE}
		onkeydown={(e: KeyboardEvent) => onenter(e, -1)}
	/>
	<fieldset class="@container flex min-w-0 flex-col gap-2">
		<legend class="mb-1.5 text-[0.8125rem] font-medium text-fg">{t('form.options')}</legend>
		{#each draft.options as option, i (option.key)}
			<div class="flex flex-col gap-2" data-row={option.key}>
				<div class="flex flex-wrap items-start gap-x-1 gap-y-2">
					<span
						class="mt-2 mr-1.5 inline-flex size-5 shrink-0 items-center justify-center rounded-sm border border-line-strong bg-sunken text-[0.6875rem] font-semibold text-muted tabular"
						aria-hidden="true"
					>
						{i + 1}
					</span>
					<Input
						bind:value={option.title}
						class="min-w-0 flex-1 basis-[calc(100%-2rem)] @md:basis-0"
						aria-label={t('form.optionN', { n: i + 1 })}
						placeholder={t('form.optionPlaceholder', { n: i + 1 })}
						maxlength={MAX_TITLE}
						data-option
						onkeydown={(e: KeyboardEvent) => onenter(e, i)}
					/>
					<PriceField
						bind:value={option.price}
						bind:error={() => priceErrors[option.key] ?? null, (v) => (priceErrors[option.key] = v)}
						name={t('price.optionN', { n: i + 1 })}
						class="ml-[1.875rem] min-w-0 flex-1 @md:ml-0 @md:w-32 @md:flex-none"
						onkeydown={(e: KeyboardEvent) => onenter(e, i)}
					/>
					<IconButton
						icon={ImagePlus}
						size="sm"
						class="mt-1 touch:mt-0.5"
						label={t('form.details', { n: i + 1 })}
						aria-expanded={option.details}
						disabled={option.details}
						onclick={() => (option.details = true)}
					/>
					<IconButton
						icon={X}
						size="sm"
						class="mt-1 touch:mt-0.5"
						label={t('form.removeOption', { n: i + 1 })}
						disabled={draft.options.length === 1}
						onclick={() => {
							draft.options.splice(i, 1);
							delete uploads[option.key];
						}}
					/>
				</div>
				{#if option.details}
					<MarkdownEditor
						bind:value={option.description}
						bind:uploading={() => !!uploads[option.key], (v) => (uploads[option.key] = v)}
						class="ml-[1.875rem]"
						{upload}
						rows={2}
						autofocus
						aria-label={t('form.details', { n: i + 1 })}
						placeholder={t('option.descriptionPlaceholder')}
						onsubmit={save}
					/>
				{/if}
			</div>
		{/each}
		<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
			<Button
				size="sm"
				variant="ghost"
				icon={Plus}
				disabled={draft.options.length >= MAX_OPTIONS}
				onclick={() => addRow()}
			>
				{t('form.moreOptions')}
			</Button>
			<span class="text-xs text-subtle">{t('form.optionsHint')}</span>
		</div>
	</fieldset>
	{#if draft.withContext}
		<MarkdownEditor
			bind:value={draft.context}
			bind:uploading={() => !!uploads.context, (v) => (uploads.context = v)}
			label={t('form.context')}
			optional
			{upload}
			rows={2}
			placeholder={t('form.contextPlaceholder')}
			onsubmit={save}
		/>
	{/if}
	<FormActions
		submit={t('form.create')}
		busy={saving}
		disabled={uploading}
		onsubmit={() => void save()}
		oncancel={cancel}
	>
		{#if !draft.withContext}
			<Button size="sm" variant="ghost" icon={TextQuote} onclick={() => (draft.withContext = true)}>
				{t('form.addContext')}
			</Button>
		{/if}
	</FormActions>
</section>
