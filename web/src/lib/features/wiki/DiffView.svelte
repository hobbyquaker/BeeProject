<script lang="ts">
	/** What is different between two versions of a page. */
	import { SvelteSet } from 'svelte/reactivity';
	import { diffRows } from './diff';
	import DiffLine from './DiffLine.svelte';
	import { t } from './messages';

	interface Props {
		before: string;
		after: string;
	}
	let { before, after }: Props = $props();

	/** Blank lines that came or went say nothing to a reader. */
	const rows = $derived(
		diffRows(before, after).filter(
			(r) => !((r.kind === 'add' || r.kind === 'del') && !r.text.trim())
		)
	);
	const opened = $derived.by(() => {
		void rows;
		return new SvelteSet<number>();
	});
	const rule = (text: string) => /^\s*\|?[\s:|-]+\|[\s:|-]*$/.test(text);
</script>

<div class="flex flex-col">
	{#each rows as row, i (i)}
		{#if row.kind === 'gap'}
			{#if opened.has(i)}
				{#each row.lines as line, j (j)}
					{#if !rule(line)}
						<div class="px-4"><DiffLine parts={[{ kind: 'same', text: line }]} /></div>
					{/if}
				{/each}
			{:else}
				<button
					type="button"
					class="my-2 flex items-center gap-3 px-4 text-xs text-subtle hover:text-fg touch:min-h-11"
					onclick={() => opened.add(i)}
				>
					<span class="h-px flex-1 bg-line"></span>
					{t('history.gap', { count: row.lines.length })}
					<span class="h-px flex-1 bg-line"></span>
				</button>
			{/if}
		{:else if row.kind === 'change'}
			<div class="border-l-[3px] border-accent py-0.5 pr-4 pl-[0.8125rem]">
				<DiffLine parts={row.parts} />
			</div>
		{:else if row.kind === 'same'}
			{#if !rule(row.text)}
				<div class="px-4"><DiffLine parts={[{ kind: 'same', text: row.text }]} /></div>
			{/if}
		{:else}
			<div
				class="border-l-[3px] py-0.5 pr-4 pl-[0.8125rem] {row.kind === 'add'
					? 'border-success bg-success-soft'
					: 'border-danger bg-danger-soft line-through decoration-danger/40'}"
			>
				<span class="sr-only">
					{t(row.kind === 'add' ? 'history.added' : 'history.removed')}:
				</span>
				<DiffLine parts={[{ kind: 'same', text: row.text }]} tone={row.kind} />
			</div>
		{/if}
	{/each}
</div>
