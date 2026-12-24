<script lang="ts">
	/** One step of the assistant in a quiet line; when it failed, why is a click away. */
	import { Check, ChevronRight, X } from '@lucide/svelte';
	import type { ToolEvent } from '$lib/api';
	import { Spinner } from '$lib/components/ui';
	import { toolLine } from './logic';
	import { t } from './messages';

	let { tool, running }: { tool: ToolEvent; running: boolean } = $props();
	const text = $derived(toolLine(tool));
	const busy = $derived(!tool.done && running);
</script>

{#snippet mark()}
	<span class="flex size-4 shrink-0 items-center justify-center">
		{#if busy}
			<Spinner size={12} label={t('tool.running')} />
		{:else if tool.failed || !tool.done}
			<X size={13} strokeWidth={2.4} class="text-danger-text" aria-label={t('tool.failed')} />
		{:else}
			<Check size={13} strokeWidth={2.4} class="text-success-text" aria-label={t('tool.done')} />
		{/if}
	</span>
{/snippet}

<!-- Steps that follow each other stand closer together than what is said. -->
{#if tool.failed && tool.error}
	<details class="group text-[0.8125rem] text-muted [&+*]:-mt-1.5">
		<summary class="flex h-6 list-none items-center gap-2 rounded-sm touch:h-9" title={text}>
			{@render mark()}
			<span class="min-w-0 truncate">{text}</span>
			<ChevronRight
				size={13}
				class="shrink-0 text-subtle transition-transform group-open:rotate-90"
				aria-hidden="true"
			/>
		</summary>
		<p class="mt-0.5 mb-2 ml-6 text-xs [overflow-wrap:anywhere] whitespace-pre-wrap">
			{t('tool.failed')}: {tool.error}
		</p>
	</details>
{:else}
	<p class="flex h-6 items-center gap-2 text-[0.8125rem] text-muted [&+*]:-mt-1.5" title={text}>
		{@render mark()}
		<span class="min-w-0 truncate">{text}</span>
	</p>
{/if}
