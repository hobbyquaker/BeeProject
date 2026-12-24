<script lang="ts">
	import type { HTMLTextareaAttributes } from 'svelte/elements';
	import Field from './Field.svelte';

	type Props = {
		value?: string;
		label?: string;
		hint?: string;
		error?: string | null;
		optional?: boolean;
		/** Grow with the content (up to `maxRows`). */
		autogrow?: boolean;
		maxRows?: number;
		ref?: HTMLTextAreaElement | null;
		class?: string;
		inputClass?: string;
	} & Omit<HTMLTextareaAttributes, 'class' | 'value'>;

	const uid = $props.id();
	let {
		value = $bindable(''),
		label,
		hint,
		error,
		optional,
		autogrow = true,
		maxRows = 16,
		ref = $bindable(null),
		class: className = '',
		inputClass = '',
		id = uid,
		rows = 3,
		...rest
	}: Props = $props();

	$effect(() => {
		void value;
		if (!autogrow || !ref) return;
		const el = ref;
		const style = getComputedStyle(el);
		const line = parseFloat(style.lineHeight) || 20;
		const extra =
			parseFloat(style.paddingTop) +
			parseFloat(style.paddingBottom) +
			parseFloat(style.borderTopWidth) +
			parseFloat(style.borderBottomWidth);
		el.style.height = 'auto';
		const max = line * maxRows + extra;
		el.style.height = `${Math.min(el.scrollHeight + 2, max)}px`;
		el.style.overflowY = el.scrollHeight + 2 > max ? 'auto' : 'hidden';
	});
</script>

<Field for={id ?? uid} {label} {hint} {error} {optional} class={className}>
	<textarea
		bind:this={ref}
		bind:value
		{id}
		{rows}
		class="bee-control block resize-none px-3 py-2 text-sm leading-relaxed touch:text-base {inputClass}"
		aria-invalid={error ? 'true' : undefined}
		aria-describedby={error || hint ? `${id}-msg` : undefined}
		{...rest}></textarea>
</Field>
