<script lang="ts">
	/**
	 * The form for one item, used to add and to edit. A link pasted into the name goes to the link
	 * field, the shop follows from it, and the name gets a first guess that is ready to be typed over.
	 * Enter saves, Escape cancels.
	 */
	import { StickyNote } from '@lucide/svelte';
	import { onMount, tick, untrack, type Snippet } from 'svelte';
	import { isApiError } from '$lib/api';
	import { Button, FormActions, Input, toast } from '$lib/components/ui';
	import { createUploader, MarkdownEditor } from '$lib/features/markdown';
	import { formatMoney, i18n, parseMoney, t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import {
		completeUrl,
		emptyDraft,
		lineTotal,
		nameFromUrl,
		vendorFromUrl,
		webUrl,
		type Draft
	} from './logic';
	import { t } from './messages';

	interface Props {
		/** What to start from; without it the form adds a new item and stays open for the next. */
		initial?: Draft;
		currency: string;
		focus?: 'name' | 'price';
		/** Rejects with the `ApiError` when saving failed; `false` keeps the form as it is. */
		onsave: (draft: Draft) => Promise<void | false>;
		oncancel: () => void;
		/** More buttons on the left (delete). */
		extra?: Snippet;
	}
	let { initial, currency, focus = 'name', onsave, oncancel, extra }: Props = $props();

	const start = untrack(() => initial ?? emptyDraft());
	const priceText = (cents: number | null) =>
		cents === null
			? ''
			: (cents / 100).toLocaleString(i18n.tag, {
					minimumFractionDigits: 2,
					maximumFractionDigits: 2,
					useGrouping: false
				});

	let name = $state(start.name);
	let url = $state(start.url);
	let vendor = $state(start.vendor);
	let quantity = $state<number | null>(start.quantity);
	let price = $state(priceText(start.unit_price_cents));
	let note = $state(start.note);
	let withNote = $state(start.note !== '');

	let saving = $state(false);
	let errors = $state<Record<string, string>>({});
	let nameInput = $state<HTMLInputElement | null>(null);
	let priceInput = $state<HTMLInputElement | null>(null);
	/** Opened with the button, so the cursor belongs there. */
	let focusNote = $state(false);
	let uploading = $state(false);
	let form = $state<HTMLFormElement | null>(null);
	const upload = $derived(
		currentProject.id === null ? undefined : createUploader(currentProject.id)
	);

	const cents = $derived(parseMoney(price));
	const total = $derived(
		quantity !== null && quantity >= 1 && cents !== null && cents >= 0
			? lineTotal(quantity, cents)
			: null
	);
	const symbol = $derived(
		new Intl.NumberFormat(i18n.tag, { style: 'currency', currency })
			.formatToParts(0)
			.find((p) => p.type === 'currency')?.value ?? currency
	);

	onMount(() => {
		const el = focus === 'price' ? priceInput : nameInput;
		el?.focus();
		if (focus === 'price') el?.select();
	});

	async function takeUrl(link: string) {
		url = link;
		if (!name.trim()) name = nameFromUrl(link);
		await tick();
		nameInput?.focus();
		nameInput?.select();
	}

	function onpaste(e: ClipboardEvent) {
		const link = webUrl(e.clipboardData?.getData('text'));
		if (!link) return;
		e.preventDefault();
		void takeUrl(link);
	}

	/** Something is on the list already: closing the form takes nothing back. */
	let added = $state(false);

	function check(): Draft | null {
		const found: Record<string, string> = {};
		// A link typed or dropped into the name is a link too.
		if (webUrl(name) && !url.trim()) {
			url = name.trim();
			name = nameFromUrl(url);
		}
		const link = completeUrl(url);
		if (!name.trim()) found.name = t('form.nameMissing');
		if (link && !webUrl(link)) found.url = t('form.urlWrong');
		if (price.trim() && (cents === null || cents < 0))
			found.unit_price_cents = t('form.priceWrong');
		if (quantity === null || !Number.isInteger(quantity) || quantity < 1)
			found.quantity = t('form.quantityWrong');
		errors = found;
		if (Object.keys(found).length > 0) return null;
		return { name, url: link, vendor, quantity: quantity!, unit_price_cents: cents, note };
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (saving || uploading) return;
		const draft = check();
		if (!draft) {
			if (errors.name) nameInput?.focus();
			return;
		}
		saving = true;
		try {
			const saved = await onsave(draft);
			if (!initial && saved !== false) {
				added = true;
				const empty = emptyDraft();
				({ name, url, vendor, quantity, note } = empty);
				price = '';
				withNote = focusNote = false;
				await tick();
				nameInput?.focus();
			}
		} catch (err) {
			if (isApiError(err, 'validation') && Object.keys(err.fields).length)
				errors = {
					...err.fields,
					// What the check above cannot know, in the user's language.
					...(err.fields.unit_price_cents ? { unit_price_cents: t('form.priceTooHigh') } : {}),
					...(err.fields.url ? { url: t('form.urlWrong') } : {})
				};
			else toast.error(err);
		} finally {
			saving = false;
		}
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape') return;
		// Only this form, not the task panel around it.
		e.preventDefault();
		e.stopPropagation();
		oncancel();
	}
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<form
	bind:this={form}
	class="@container flex flex-col gap-3"
	onsubmit={submit}
	{onkeydown}
	novalidate
>
	<Input
		bind:ref={nameInput}
		bind:value={name}
		label={t('form.name')}
		placeholder={t('form.namePlaceholder')}
		error={errors.name}
		maxlength={300}
		autocomplete="off"
		{onpaste}
	/>
	<div class="grid grid-cols-2 items-start gap-3 @lg:grid-cols-[2fr_1fr_5.5rem_8rem]">
		<Input
			bind:value={url}
			class="max-@lg:col-span-2"
			label={t('form.url')}
			placeholder="https://…"
			inputmode="url"
			error={errors.url}
			autocomplete="off"
		/>
		<Input
			bind:value={vendor}
			class="max-@lg:col-span-2"
			label={t('form.vendor')}
			placeholder={vendorFromUrl(completeUrl(url)) ?? t('form.vendorPlaceholder')}
			error={errors.vendor}
			maxlength={100}
			autocomplete="off"
		/>
		<Input
			bind:value={quantity}
			label={t('form.quantity')}
			type="number"
			min={1}
			step={1}
			inputmode="numeric"
			error={errors.quantity}
			inputClass="tabular"
		/>
		<Input
			bind:ref={priceInput}
			bind:value={price}
			label={t('form.price')}
			inputmode="decimal"
			error={errors.unit_price_cents}
			inputClass="tabular"
			autocomplete="off"
		>
			{#snippet trailing()}<span class="text-xs">{symbol}</span>{/snippet}
		</Input>
	</div>
	{#if withNote}
		<MarkdownEditor
			bind:value={note}
			bind:uploading
			label={t('form.note')}
			placeholder={t('form.notePlaceholder')}
			error={errors.note}
			rows={2}
			maxRows={10}
			autofocus={focusNote}
			{upload}
			onsubmit={() => form?.requestSubmit()}
			{oncancel}
		/>
	{/if}
	{#if total !== null && quantity !== 1}
		<p class="text-right text-[0.8125rem] text-muted tabular">
			{t('form.total')} <b class="font-semibold text-fg">{formatMoney(total, currency)}</b>
		</p>
	{/if}
	<FormActions
		submit={initial ? core('common.save') : t('form.addMore')}
		cancel={added ? core('common.close') : undefined}
		busy={saving}
		disabled={uploading}
		{oncancel}
	>
		{@render extra?.()}
		{#if !withNote}
			<Button
				variant="ghost"
				size="sm"
				icon={StickyNote}
				onclick={() => (withNote = focusNote = true)}
			>
				{t('form.addNote')}
			</Button>
		{/if}
	</FormActions>
</form>
