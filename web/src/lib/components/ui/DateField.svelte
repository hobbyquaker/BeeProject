<script lang="ts">
	/**
	 * The one field for a date. Shows it in the interface's language, understands what people type
	 * ("24.12.", "12/24", "tomorrow", "friday", "+3": see date-input.ts) and has a month to pick from; on a
	 * phone it opens a sheet. The value is `YYYY-MM-DD`, or `''` for no date.
	 *
	 *   <DateField label="Target date" optional bind:value={date} bind:invalid={dateInvalid} />
	 *
	 * The value changes on Enter, on leaving the field and on picking. A text that was not understood stays in the
	 * field with a message and leaves the value alone: `invalid` is true, and the form must not be saved.
	 * `readonly` shows the date as text. For "from – to" use DateRangeField.
	 */
	import { CalendarDays } from '@lucide/svelte';
	import { Popover as P } from 'bits-ui';
	import { tick, untrack } from 'svelte';
	import { formatDate, t } from '$lib/i18n/index.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { DateDraft, type DateLimits } from './date-draft.svelte';
	import DatePanel from './DatePanel.svelte';
	import DatePicker from './DatePicker.svelte';
	import Field from './Field.svelte';
	import type { Size } from './types';

	interface Props extends DateLimits {
		value?: string | null;
		label?: string;
		hint?: string;
		error?: string | null;
		optional?: boolean;
		/** True while the field holds a text that is not a date. Set it to false to drop that text. */
		invalid?: boolean;
		onchange?: (date: string) => void;
		/** Offer "no date" in the picker. */
		clearable?: boolean;
		/** The other end of the period, marked in the month. */
		marked?: string | null;
		readonly?: boolean;
		disabled?: boolean;
		autofocus?: boolean;
		size?: Size;
		placeholder?: string;
		/** The input, or the button that stands for it on a phone. */
		ref?: HTMLElement | null;
		id?: string;
		'aria-label'?: string;
		class?: string;
		inputClass?: string;
	}
	const uid = $props.id();
	let {
		value = $bindable(''),
		label,
		hint,
		error,
		optional,
		invalid = $bindable(false),
		onchange,
		clearable = true,
		marked,
		min,
		max,
		prefer,
		readonly = false,
		disabled = false,
		autofocus = false,
		size = 'md',
		placeholder,
		ref = $bindable(null),
		id = uid,
		'aria-label': ariaLabel,
		class: className = '',
		inputClass = ''
	}: Props = $props();

	const draft = new DateDraft(() => ({ min, max, prefer }));
	let open = $state(false);
	let frame = $state<HTMLElement | null>(null);
	let content = $state<HTMLElement | null>(null);
	let input = $state<HTMLInputElement | null>(null);

	const message = $derived(draft.message ?? error ?? null);
	const name = $derived(label ?? ariaLabel ?? t('date.type'));
	const sizes = {
		sm: 'h-7 pl-2.5 text-[0.8125rem] touch:h-10',
		md: 'h-9 pl-3 text-sm touch:h-11',
		lg: 'h-11 pl-3.5 text-[0.9375rem] touch:h-12'
	};

	// Another value, or `invalid` taken back from outside ("discard"): what was typed is out of date.
	$effect(() => {
		void value;
		untrack(() => {
			draft.reset();
			invalid = false;
		});
	});
	$effect(() => {
		if (!invalid) untrack(() => draft.problem && draft.reset());
	});

	function set(date: string) {
		draft.reset();
		invalid = false;
		if (date === (value ?? '')) return;
		value = date;
		onchange?.(date);
	}
	/** Take what was typed; false when it is not a date. */
	function commit(): boolean {
		if (draft.text === null) return true;
		const date = draft.take();
		if (date === null) {
			invalid = true;
			return false;
		}
		set(date);
		return true;
	}
	function pick(date: string) {
		set(date);
		open = false;
		input?.focus();
	}
	async function intoMonth() {
		open = true;
		await tick();
		content
			?.querySelector<HTMLElement>('[data-bits-day][tabindex="0"], [data-bits-day][data-selected]')
			?.focus();
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowDown') {
			e.preventDefault();
			void intoMonth();
		} else if (e.key === 'Escape' && open) {
			// Only the month; the next Escape is for the form or dialog around.
			e.preventDefault();
			e.stopPropagation();
			open = false;
		} else if (e.key === 'Enter') {
			// The form is sent with this Enter, unless the text is not a date.
			if (!commit()) e.preventDefault();
			open = false;
		}
	}
	function onblur(e: FocusEvent) {
		if (content?.contains(e.relatedTarget as Node | null)) return;
		open = false;
		commit();
	}
</script>

{#if readonly}
	<Field {label} {hint} class={className}>
		<p class="flex min-h-9 items-center text-sm {value ? 'text-fg' : 'text-subtle'}">
			{value ? formatDate(value, 'long') : t('date.none')}
		</p>
	</Field>
{:else if viewport.isMobile}
	<Field for={id} {label} {hint} error={message} {optional} class={className}>
		<DatePicker {value} label={name} {marked} {clearable} {min} {max} {prefer} onchange={set}>
			{#snippet trigger(props)}
				<!-- svelte-ignore a11y_autofocus -->
				<button
					{...props}
					bind:this={ref}
					{id}
					type="button"
					{disabled}
					{autofocus}
					class="bee-control flex items-center justify-between gap-2 pr-2.5 text-left touch:text-base {sizes[
						size
					]} {inputClass}"
					aria-label="{name}: {value ? formatDate(value, 'long') : t('date.none')}"
					aria-describedby={message || hint ? `${id}-msg` : undefined}
				>
					<span class="truncate {value ? 'tabular' : 'text-subtle'}">
						{draft.shown(value) || (placeholder ?? t('date.none'))}
					</span>
					<CalendarDays size={16} class="shrink-0 text-subtle" aria-hidden="true" />
				</button>
			{/snippet}
		</DatePicker>
	</Field>
{:else}
	<Field for={id} {label} {hint} error={message} {optional} class={className}>
		<div class="relative {inputClass}" bind:this={frame}>
			<!-- svelte-ignore a11y_autofocus -->
			<input
				bind:this={() => input, (el) => (input = ref = el)}
				{id}
				type="text"
				role="combobox"
				aria-haspopup="dialog"
				aria-expanded={open}
				aria-controls="{id}-month"
				aria-label={ariaLabel}
				aria-invalid={message ? 'true' : undefined}
				aria-describedby={message || hint ? `${id}-msg` : undefined}
				value={draft.shown(value)}
				placeholder={placeholder ?? t('date.placeholder')}
				{disabled}
				{autofocus}
				autocomplete="off"
				spellcheck={false}
				class="bee-control pr-8 tabular touch:text-base {sizes[size]}"
				oninput={(e) => {
					draft.type(e.currentTarget.value);
					invalid = false;
					open = true;
				}}
				onclick={() => (open = true)}
				{onkeydown}
				{onblur}
			/>
			<!-- Not a Tab stop: arrow down in the field does the same. -->
			<button
				type="button"
				tabindex="-1"
				{disabled}
				class="absolute inset-y-0 right-0 flex w-8 items-center justify-center rounded-md text-subtle transition-colors hover:text-fg disabled:pointer-events-none disabled:opacity-50"
				aria-label="{t('date.calendar')}: {name}"
				onclick={() => (open ? (open = false) : void intoMonth())}
			>
				<CalendarDays size={size === 'sm' ? 14 : 16} aria-hidden="true" />
			</button>
		</div>
	</Field>
	<P.Root bind:open>
		<P.Portal>
			<P.Content
				bind:ref={content}
				id="{id}-month"
				customAnchor={frame}
				align="start"
				sideOffset={6}
				collisionPadding={8}
				trapFocus={false}
				aria-label={name}
				onOpenAutoFocus={(e) => e.preventDefault()}
				onCloseAutoFocus={(e) => e.preventDefault()}
				onInteractOutside={(e) => {
					if (frame?.contains(e.target as Node)) e.preventDefault();
				}}
				onEscapeKeydown={() => input?.focus()}
				onfocusout={(e) => {
					const to = e.relatedTarget as Node | null;
					if (!to || content?.contains(to) || frame?.contains(to)) return;
					open = false;
					commit();
				}}
				class="bee-popover z-50 max-h-[var(--bits-popover-content-available-height)] w-80 max-w-[calc(100vw-1rem)] overflow-y-auto p-3"
			>
				<DatePanel
					{value}
					onpick={pick}
					label={name}
					{marked}
					{clearable}
					{min}
					{max}
					{prefer}
					{draft}
				/>
			</P.Content>
		</P.Portal>
	</P.Root>
{/if}
