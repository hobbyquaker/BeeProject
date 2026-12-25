<script lang="ts">
	/**
	 * The form for one booking, to plan and to edit it. Somebody new is added to the address book
	 * on the way. Enter saves, Escape cancels.
	 */
	import { StickyNote } from '@lucide/svelte';
	import { onMount, untrack, type Snippet } from 'svelte';
	import {
		api,
		COMMISSION_STATES,
		isApiError,
		type CommissionState,
		type Contractor,
		type Id
	} from '$lib/api';
	import { Button, Checkbox, FormActions, Input, Select, toast } from '$lib/components/ui';
	import { createUploader, MarkdownEditor } from '$lib/features/markdown';
	import { parseMoney, t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import AppointmentFields from './AppointmentFields.svelte';
	import ContractorPicker from './ContractorPicker.svelte';
	import { currencySymbol, moneyText } from './format';
	import {
		canBePaid,
		checkContractor,
		checkDraft,
		contractorData,
		emptyDraft,
		type ContractorDraft,
		type Draft
	} from './logic';
	import { t } from './messages';
	import { AddressBook } from './store.svelte';

	interface Props {
		/** The task it is for; files dropped into the note are attached to it. */
		taskId: Id | null;
		initial?: Draft;
		/** The provider of `initial`. */
		contractor?: Contractor | null;
		currency: string;
		focus?: 'title' | 'who';
		/** It has payments already: they are changed on the card, not here. */
		hasPayments?: boolean;
		/** An existing booking is changed (other labels, the state "turned down" too). */
		editing?: boolean;
		/** Offer to make a subtask of it (a new booking on a task that can have some). */
		splittable?: boolean;
		/** Rejects with the `ApiError` when saving failed; `false` keeps the form as it is. */
		onsave: (draft: Draft, asSubtask: boolean) => Promise<void | false>;
		oncancel: () => void;
		extra?: Snippet;
	}
	let {
		taskId,
		initial,
		contractor = null,
		currency,
		focus = 'who',
		hasPayments = false,
		editing = false,
		splittable = false,
		onsave,
		oncancel,
		extra
	}: Props = $props();

	const first = untrack(() => initial ?? emptyDraft());
	let title = $state(first.title);
	let who = $state.raw<Contractor | null>(untrack(() => contractor));
	let fresh = $state<ContractorDraft | null>(null);
	let stage = $state<CommissionState>(first.state);
	let quote = $state(moneyText(first.quote_cents));
	let final = $state(moneyText(first.final_cents));
	let paid = $state(first.paid);
	let asSubtask = $state(false);
	/** The title is the name of the subtask, so it is needed. */
	const named = $derived(splittable && asSubtask);
	let start = $state(first.appointment_start);
	let end = $state(first.appointment_end);
	let startTime = $state(first.appointment_start_time);
	let endTime = $state(first.appointment_end_time);
	let datesInvalid = $state(false);
	let note = $state(first.note);
	let withNote = $state(first.note !== '');
	let focusNote = $state(false);
	let uploading = $state(false);

	let saving = $state(false);
	let errors = $state<Record<string, string>>({});
	let freshErrors = $state<Partial<Record<keyof ContractorDraft, string>>>({});
	let listOpen = $state(false);
	let titleInput = $state<HTMLInputElement | null>(null);
	let form = $state<HTMLFormElement | null>(null);

	const book = new AddressBook();
	$effect(() => book.connect());
	onMount(() => {
		if (focus === 'title') titleInput?.focus();
	});

	const upload = $derived(
		currentProject.id === null || taskId === null
			? undefined
			: createUploader(currentProject.id, taskId)
	);
	const states = $derived(
		COMMISSION_STATES.filter((s) => editing || s !== 'rejected').map((s) => ({
			value: s,
			label: core(`commissionState.${s}`)
		}))
	);
	const money = $derived(canBePaid(stage));

	/** A price means the quote is there. */
	function onquote() {
		if (quote.trim() && (stage === 'planned' || stage === 'requested')) stage = 'quoted';
	}

	function check(): Draft | null {
		const found: Record<string, string> = {};
		const cents = (text: string, field: string) => {
			const v = parseMoney(text);
			if (text.trim() && (v === null || v < 0)) found[field] = t('error.money');
			return v;
		};
		const draft: Draft = {
			title,
			contractor_id: who?.id ?? null,
			state: stage,
			quote_cents: cents(quote, 'quote_cents'),
			final_cents: cents(final, 'final_cents'),
			paid,
			appointment_start: start,
			appointment_end: end,
			appointment_start_time: startTime,
			appointment_end_time: endTime,
			note
		};
		const texts = {
			appointment_start: 'error.start',
			appointment_end: 'error.end',
			appointment_start_time: 'error.startTime',
			appointment_end_time: 'error.endTime'
		} as const;
		for (const e of checkDraft(draft)) found[e] = t(texts[e]);
		if (named && !title.trim()) found.title = t('error.title');
		freshErrors = fresh
			? Object.fromEntries(checkContractor(fresh).map((e) => [e, t(`error.${e}`)]))
			: {};
		errors = found;
		return Object.keys(found).length + Object.keys(freshErrors).length === 0 ? draft : null;
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (saving || uploading) return;
		const draft = check();
		if (!draft || datesInvalid) {
			if (errors.title) titleInput?.focus();
			return;
		}
		saving = true;
		try {
			if (fresh) {
				try {
					// Kept as the choice, so a second try after an error does not add it twice.
					who = await api.contractors.create(contractorData(fresh));
					fresh = null;
				} catch (err) {
					if (!isApiError(err, 'validation')) throw err;
					freshErrors = err.fields;
					return;
				}
				draft.contractor_id = who.id;
			}
			await onsave(draft, named);
		} catch (err) {
			if (isApiError(err, 'validation') && Object.keys(err.fields).length)
				errors = {
					...err.fields,
					...(err.fields.quote_cents ? { quote_cents: t('error.moneyHigh') } : {}),
					...(err.fields.final_cents ? { final_cents: t('error.moneyHigh') } : {})
				};
			else toast.error(err);
		} finally {
			saving = false;
		}
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape') return;
		// Only this form (or its open list), not the task panel around it.
		if (listOpen || e.defaultPrevented) return;
		e.preventDefault();
		e.stopPropagation();
		oncancel();
	}
</script>

{#snippet unit()}<span class="text-xs">{currencySymbol(currency)}</span>{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<form
	bind:this={form}
	class="@container flex flex-col gap-3"
	onsubmit={submit}
	{onkeydown}
	novalidate
>
	<ContractorPicker
		book={book.list}
		bind:value={who}
		bind:fresh
		bind:open={listOpen}
		errors={freshErrors}
		autofocus={focus === 'who'}
	/>
	<div class="grid grid-cols-2 items-start gap-3 @md:grid-cols-4">
		<Select
			bind:value={stage}
			items={states}
			label={t('form.state')}
			error={errors.state}
			class="col-span-2"
		/>
		<Input
			bind:value={quote}
			label={t('form.quote')}
			error={errors.quote_cents}
			inputmode="decimal"
			inputClass="tabular"
			class={money ? '' : 'col-span-2'}
			autocomplete="off"
			onchange={onquote}
			trailing={unit}
		/>
		{#if money}
			<Input
				bind:value={final}
				label={t('form.final')}
				error={errors.final_cents}
				inputmode="decimal"
				inputClass="tabular"
				autocomplete="off"
				trailing={unit}
			/>
		{/if}
		<AppointmentFields
			bind:start
			bind:end
			bind:startTime
			bind:endTime
			bind:invalid={datesInvalid}
			startLabel={t('form.start')}
			endLabel={t('form.end')}
			endHint={t('form.endHint')}
			startError={errors.appointment_start}
			endError={errors.appointment_end}
			startTimeError={errors.appointment_start_time}
			endTimeError={errors.appointment_end_time}
			class="col-span-full"
		/>
	</div>
	{#if money && !hasPayments}<Checkbox bind:checked={paid} label={t('form.paid')} />{/if}
	{#if splittable}
		<Checkbox
			bind:checked={asSubtask}
			label={t('form.asSubtask')}
			description={t('form.asSubtaskHint')}
		/>
	{/if}
	<Input
		bind:ref={titleInput}
		bind:value={title}
		label={t(named ? 'form.subtaskName' : 'form.title')}
		placeholder={t(named ? 'form.subtaskPlaceholder' : 'form.titlePlaceholder')}
		hint={named ? undefined : t('form.titleHint')}
		error={errors.title}
		optional={!named}
		maxlength={300}
		autocomplete="off"
	/>
	{#if withNote}
		<MarkdownEditor
			bind:value={note}
			bind:uploading
			label={t('form.note')}
			placeholder={t('form.notePlaceholder')}
			error={errors.note}
			rows={3}
			maxRows={12}
			autofocus={focusNote}
			{upload}
			onsubmit={() => form?.requestSubmit()}
			{oncancel}
		/>
	{/if}
	<FormActions
		submit={editing ? core('common.save') : t('form.save')}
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
