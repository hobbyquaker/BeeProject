<script lang="ts">
	/**
	 * The one field for a time of day. Understands what people type ("14", "14.30", "2 pm": see
	 * time-input.ts) and shows it on the 24-hour clock; a phone opens its own wheel. The value is `HH:MM`, or
	 * `''` for no time.
	 *
	 *   <TimeField label="Time" optional bind:value={time} bind:invalid={timeInvalid} />
	 *
	 * As in DateField the value changes on Enter and on leaving the field, and a text that is no time stays
	 * with a message: `invalid` is true, and the form must not be saved.
	 */
	import { untrack } from 'svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import Input from './Input.svelte';
	import { readTime } from './time-input';

	interface Props {
		value?: string | null;
		label: string;
		hint?: string;
		error?: string | null;
		optional?: boolean;
		/** True while the field holds a text that is not a time. */
		invalid?: boolean;
		disabled?: boolean;
		class?: string;
	}
	let {
		value = $bindable(''),
		label,
		hint,
		error,
		optional,
		invalid = $bindable(false),
		disabled = false,
		class: className = ''
	}: Props = $props();

	/** What is being typed; `null`: the field shows the value. */
	let text = $state<string | null>(null);

	// Another value from outside: what was typed is out of date.
	$effect(() => {
		void value;
		untrack(() => {
			text = null;
			invalid = false;
		});
	});

	/** Take what was typed; false when it is not a time. */
	function commit(): boolean {
		if (text === null) return true;
		const time = readTime(text);
		invalid = time === null;
		if (time === null) return false;
		value = time;
		text = null;
		return true;
	}
</script>

{#if viewport.isPhone}
	<Input
		type="time"
		value={value ?? ''}
		{label}
		{hint}
		{error}
		{optional}
		{disabled}
		class={className}
		inputClass="tabular"
		oninput={(e) => (value = e.currentTarget.value.slice(0, 5))}
	/>
{:else}
	<Input
		value={text ?? value ?? ''}
		{label}
		{hint}
		error={invalid ? t('time.unknown') : error}
		{optional}
		{disabled}
		class={className}
		inputClass="tabular"
		placeholder={t('time.placeholder')}
		autocomplete="off"
		spellcheck={false}
		oninput={(e) => {
			text = e.currentTarget.value;
			invalid = false;
		}}
		onblur={commit}
		onkeydown={(e) => {
			// The form is sent with this Enter, unless the text is not a time.
			if (e.key === 'Enter' && !commit()) e.preventDefault();
		}}
	/>
{/if}
