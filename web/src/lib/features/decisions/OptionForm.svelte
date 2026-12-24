<script lang="ts">
	/** Add or edit one option: a title and, on demand, details with pictures. */
	import { ImagePlus } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import type { DecisionOption, DecisionOptionInput, Id } from '$lib/api';
	import { Button, FormActions, Input } from '$lib/components/ui';
	import { createUploader, MarkdownEditor } from '$lib/features/markdown';
	import { i18n, parseMoney, t as core } from '$lib/i18n/index.svelte';
	import { dropForm, keepForm, newOptionField, optionField, readForm } from './drafts';
	import { formKeys } from './escape';
	import { useCurrency } from './currency';
	import { MAX_TITLE, priceText, readPrice, textOrNull } from './logic';
	import { t } from './messages';
	import PriceField from './PriceField.svelte';

	interface Props {
		projectId: Id;
		/** Whose option it is: what is typed is kept under them. */
		taskId: Id;
		decisionId: Id;
		/** Without it a new option is added, and the form stays for the next one. */
		option?: DecisionOption;
		/** A new option whole, of an existing one what was changed. */
		onsave: (data: DecisionOptionInput) => Promise<unknown>;
		onclose: () => void;
	}
	let { projectId, taskId, decisionId, option, onsave, onclose }: Props = $props();

	// The form keeps what it started with; live updates do not touch what is being typed.
	// svelte-ignore state_referenced_locally
	const start = option;
	// svelte-ignore state_referenced_locally
	const owner = taskId;
	// svelte-ignore state_referenced_locally
	const field = start ? optionField(start.id) : newOptionField(decisionId);
	const saved = {
		title: start?.title ?? '',
		description: start?.description ?? '',
		price: priceText(start?.price_cents, i18n.tag)
	};
	const kept = readForm(owner, field, saved);
	const base = kept?.base ?? saved;
	let title = $state((kept?.values ?? saved).title);
	let description = $state((kept?.values ?? saved).description);
	let price = $state((kept?.values ?? saved).price);
	// svelte-ignore state_referenced_locally
	let details = $state(!!description);
	let priceError = $state<'invalid' | 'tooHigh' | null>(null);
	const currency = useCurrency();
	let uploading = $state(false);
	let saving = $state(false);
	let input = $state<HTMLInputElement | null>(null);
	// svelte-ignore state_referenced_locally
	const upload = createUploader(projectId);

	let closed = false;

	onMount(() => {
		// A kept draft shows itself without taking the focus.
		if (!kept) input?.focus();
	});
	$effect(() => {
		const now = { title, description, price };
		if (!closed && !uploading) keepForm(owner, field, now, base);
	});

	function close() {
		closed = true;
		dropForm(owner, field);
		onclose();
	}

	async function save() {
		if (!title.trim() || uploading || saving) return;
		const read = readPrice(price, parseMoney, currency());
		if (!read.ok) {
			priceError = read.error;
			return;
		}
		saving = true;
		const data: DecisionOptionInput = {
			title: title.trim(),
			description: textOrNull(description),
			price_cents: read.cents
		};
		// A draft can be days old: what was not touched here stays as others left it.
		if (start && description === base.description) delete data.description;
		if (start && price === base.price) delete data.price_cents;
		if (option && title === base.title) data.title = option.title;
		const ok = await onsave(data);
		saving = false;
		if (!ok) return;
		if (start) return close();
		title = '';
		description = '';
		price = '';
		details = false;
		input?.focus();
	}

	function onenter(e: KeyboardEvent) {
		if (e.key !== 'Enter' || e.isComposing || e.ctrlKey || e.metaKey) return;
		e.preventDefault();
		void save();
	}
</script>

<div
	class="flex flex-col gap-3 rounded-xl border border-line-strong bg-surface p-3 shadow-sm"
	{@attach formKeys({ escape: close, submit: save })}
>
	<div class="flex flex-wrap items-start gap-2">
		<Input
			bind:ref={input}
			bind:value={title}
			class="min-w-0 flex-[1_1_12rem]"
			aria-label={t('option.title')}
			placeholder={t('option.titlePlaceholder')}
			maxlength={MAX_TITLE}
			onkeydown={onenter}
		/>
		<PriceField
			bind:value={price}
			bind:error={priceError}
			class="flex-[1_1_7rem] sm:max-w-40"
			onkeydown={onenter}
		/>
	</div>
	{#if details}
		<MarkdownEditor
			bind:value={description}
			bind:uploading
			{upload}
			rows={3}
			aria-label={t('option.description')}
			placeholder={t('option.descriptionPlaceholder')}
			onsubmit={save}
			oncancel={close}
		/>
	{/if}
	<FormActions
		submit={start ? core('common.save') : core('common.add')}
		cancel={start ? undefined : core('common.close')}
		busy={saving}
		disabled={!title.trim() || uploading}
		onsubmit={() => void save()}
		oncancel={close}
	>
		{#if !details}
			<Button size="sm" variant="ghost" icon={ImagePlus} onclick={() => (details = true)}>
				{t('option.addDetails')}
			</Button>
		{/if}
	</FormActions>
</div>
