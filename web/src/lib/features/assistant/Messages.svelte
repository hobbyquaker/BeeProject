<script lang="ts">
	/** What was said and done, in order. */
	import { Brain, CircleAlert } from '@lucide/svelte';
	import { Button } from '$lib/components/ui';
	import Markdown from '$lib/features/markdown/Markdown.svelte';
	import { chat } from './chat.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { actionLabel, actionsOf, codeText, noteLine } from './logic';
	import { t } from './messages';
	import MessageFiles from './MessageFiles.svelte';
	import ProposalCard from './ProposalCard.svelte';
	import Sources from './Sources.svelte';
	import ToolLine from './ToolLine.svelte';

	/** What went wrong last can be resolved with one click, as long as nothing came after it. */
	const lastSeq = $derived(chat.shown.items.at(-1)?.seq);
	const admin = $derived(session.user?.admin ?? false);
</script>

{#snippet actions(code: string)}
	{#each actionsOf(code, admin) as action, i (action)}
		<Button
			size="sm"
			variant={i === 0 ? 'secondary' : 'ghost'}
			onclick={() => void chat.resolve(action)}
		>
			{actionLabel(action)}
		</Button>
	{/each}
{/snippet}

<div class="flex flex-col gap-3" role="log" aria-label={t('title')} aria-live="off">
	{#each chat.shown.items as item (item.seq)}
		{#if item.kind === 'user'}
			<div class="ml-auto flex max-w-[88%] flex-col items-end gap-1.5 not-first:mt-3">
				{#if item.files.length}<MessageFiles files={item.files} />{/if}
				{#if item.text}
					<div
						class="max-w-full rounded-2xl rounded-br-md bg-accent-soft px-3.5 py-2 text-sm [overflow-wrap:anywhere] whitespace-pre-wrap text-fg"
					>
						{item.text}
					</div>
				{/if}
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
		{:else if item.kind === 'line'}
			<p
				class="flex items-center gap-3 text-xs text-pretty text-subtle before:h-px before:min-w-4 before:flex-1 before:bg-line after:h-px after:min-w-4 after:flex-1 after:bg-line"
				data-line={item.what}
			>
				<span class="max-w-[85%] text-center">
					{item.what === 'carried'
						? t('line.carried', { title: item.text || t('chats.untitled') })
						: t('line.rolled')}
				</span>
			</p>
		{:else if item.code === 'stopped'}
			<div class="flex min-h-7 flex-wrap items-center gap-x-3 gap-y-1">
				<p class="text-[0.8125rem] text-subtle">{codeText('stopped')}</p>
				{#if item.seq === lastSeq && !chat.running}{@render actions(item.code)}{/if}
			</div>
		{:else}
			{const resolvable = $derived(
				item.seq === lastSeq && !chat.running && actionsOf(item.code, admin).length > 0
			)}
			<div
				role="alert"
				class="flex flex-col gap-2 rounded-lg bg-danger-soft px-3 py-2 text-[0.8125rem] text-danger-text"
			>
				<p class="flex items-start gap-2">
					<CircleAlert size={15} class="mt-0.5 shrink-0" aria-hidden="true" />
					{codeText(item.code) ?? t('error.unknown')}
				</p>
				{#if resolvable}
					<div class="flex flex-wrap gap-2 pl-[23px]">{@render actions(item.code)}</div>
				{/if}
			</div>
		{/if}
	{/each}
</div>
