<script lang="ts">
	/** What was said and done, in order. */
	import { Brain, CircleAlert } from '@lucide/svelte';
	import { Button } from '$lib/components/ui';
	import Markdown from '$lib/features/markdown/Markdown.svelte';
	import { chat } from './chat.svelte';
	import { codeText, noteLine } from './logic';
	import { t } from './messages';
	import ProposalCard from './ProposalCard.svelte';
	import Sources from './Sources.svelte';
	import ToolLine from './ToolLine.svelte';
</script>

<div class="flex flex-col gap-3" role="log" aria-label={t('title')} aria-live="off">
	{#each chat.shown.items as item (item.seq)}
		{#if item.kind === 'user'}
			<div
				class="ml-auto max-w-[88%] rounded-2xl rounded-br-md bg-accent-soft px-3.5 py-2 text-sm [overflow-wrap:anywhere] whitespace-pre-wrap text-fg not-first:mt-3"
			>
				{item.text}
			</div>
		{:else if item.kind === 'answer'}
			<Markdown source={item.text} size="sm" />
		{:else if item.kind === 'tool'}
			<ToolLine tool={item.tool} running={chat.running} />
		{:else if item.kind === 'proposal'}
			<ProposalCard proposal={item.proposal} />
		{:else if item.kind === 'note'}
			<div class="flex min-h-7 items-start gap-2 text-[0.8125rem] text-muted">
				<Brain size={14} class="mt-[7px] shrink-0 text-subtle" aria-hidden="true" />
				<span class="min-w-0 flex-1 py-1 [overflow-wrap:anywhere]">{noteLine(item.event)}</span>
				<!-- The same width before and after, so the text does not break anew. -->
				<span class="flex min-h-7 w-32 shrink-0 items-center justify-end">
					{#if item.undone}
						<span class="text-xs text-subtle">{t('note.undone')}</span>
					{:else if item.event.action === 'pending'}
						<Button
							size="sm"
							variant="ghost"
							disabled={chat.acting !== null}
							onclick={() => void chat.answerNote(item, false)}
						>
							{t('note.no')}
						</Button>
						<Button
							size="sm"
							disabled={chat.acting !== null}
							onclick={() => void chat.answerNote(item, true)}
						>
							{t('note.yes')}
						</Button>
					{:else if item.event.action !== 'declined'}
						<Button
							size="sm"
							variant="ghost"
							disabled={chat.acting !== null}
							onclick={() => void chat.undoNote(item)}
						>
							{t('common.undo')}
						</Button>
					{/if}
				</span>
			</div>
		{:else if item.kind === 'sources'}
			<Sources sources={item.sources} />
		{:else if item.code === 'stopped'}
			<p class="text-[0.8125rem] text-subtle">{codeText('stopped')}</p>
		{:else}
			<p
				role="alert"
				class="flex items-start gap-2 rounded-lg bg-danger-soft px-3 py-2 text-[0.8125rem] text-danger-text"
			>
				<CircleAlert size={15} class="mt-0.5 shrink-0" aria-hidden="true" />
				{codeText(item.code) ?? t('error.unknown')}
			</p>
		{/if}
	{/each}
</div>
