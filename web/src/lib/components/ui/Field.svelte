<script lang="ts">
	/** Label, hint and error around a control. Input, Textarea and Select use it themselves. */
	import type { Snippet } from 'svelte';
	import { t } from '$lib/i18n/index.svelte';

	interface Props {
		/** The id of the control, for the label. */
		for?: string;
		label?: string;
		hint?: string;
		/** Replaces the hint and marks the field invalid. */
		error?: string | null;
		/** Adds "(optional)" to the label. */
		optional?: boolean;
		class?: string;
		children: Snippet;
	}
	let {
		for: htmlFor,
		label,
		hint,
		error,
		optional = false,
		class: className = '',
		children
	}: Props = $props();
</script>

<div class="flex min-w-0 flex-col gap-1.5 {className}">
	{#if label}
		<label for={htmlFor} class="text-[0.8125rem] leading-5 font-medium text-fg">
			{label}
			{#if optional}<span class="font-normal text-subtle">({t('common.optional')})</span>{/if}
		</label>
	{/if}
	{@render children()}
	{#if error}
		<p id={htmlFor ? `${htmlFor}-msg` : undefined} class="text-xs text-danger-text" role="alert">
			{error}
		</p>
	{:else if hint}
		<p id={htmlFor ? `${htmlFor}-msg` : undefined} class="text-xs text-muted">{hint}</p>
	{/if}
</div>
