<script lang="ts">
	/**
	 * What the assistant would change, or has changed: every operation in a sentence, what is written
	 * with it, texts as a comparison, and what the person does with it. The line above the buttons and
	 * the buttons keep their place in every state, and so does what somebody has unfolded.
	 */
	import {
		Check,
		ChevronRight,
		CircleAlert,
		Pencil,
		Plus,
		TriangleAlert,
		Undo2
	} from '@lucide/svelte';
	import { SvelteMap } from 'svelte/reactivity';
	import { page } from '$app/state';
	import type { Proposal, ProposalItem, ProposalTarget } from '$lib/api';
	import { Button } from '$lib/components/ui';
	import DiffView from '$lib/features/wiki/DiffView.svelte';
	import { pageHref } from '$lib/features/wiki/text';
	import { projects } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { assistant } from './assistant.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { chat } from './chat.svelte';
	import { host } from './logic';
	import { t } from './messages';
	import {
		details,
		fieldName,
		fieldValue,
		groups,
		keptText,
		sourceText,
		stateText
	} from './proposal';

	let { proposal }: { proposal: Proposal } = $props();

	/** Texts that were opened or closed by hand; a new state of the proposal leaves them as they are. */
	const unfolded = new SvelteMap<string, boolean>();
	const list = $derived(groups(proposal.items));
	const open = $derived(proposal.state === 'proposed');
	const busy = $derived(chat.acting === proposal.id);
	const off = $derived(open && assistant.status?.write_access === 'off');
	const warnings = $derived([
		...(proposal.warnings ?? []),
		...proposal.items.flatMap((i) => i.warnings ?? []),
		...proposal.items.flatMap((i) =>
			i.similar ? [t('card.similar', { name: i.similar, title: i.title ?? '' })] : []
		)
	]);
	const kept = $derived(proposal.items.filter((i) => i.state === 'kept'));
	/** An undo that left something says so at the items; the rest is a failure. */
	const failed = $derived(
		proposal.error && !kept.length ? t(open ? 'card.failed' : 'card.undoFailed') : null
	);
	const faded = $derived(proposal.state === 'discarded' || proposal.state === 'undone');

	const currency = (item: ProposalItem) =>
		(item.project && projects.byKey(item.project)?.currency) || 'EUR';

	/** Where a task or page is, when it is there: made by applying, or there before. */
	function href(target: ProposalTarget | undefined): string | null {
		if (target?.path !== undefined && target.kind === 'wiki_page') return pageHref(target.path);
		if (target?.kind === 'provider') {
			// The address book is a tab of a project's page: from elsewhere there is no way to it.
			const base = /\/([pm])\/\[key\]/.exec(page.route.id ?? '')?.[1];
			return base ? `/${base}/${page.params.key}/contractors?view=book` : null;
		}
		if (!target?.ref) return null;
		return /\/[pm]\/\[key\]/.test(page.route.id ?? '')
			? taskPanel.href(target.ref)
			: `/t/${encodeURIComponent(target.ref)}`;
	}
	const made = (item: ProposalItem) => (proposal.state === 'applied' ? href(item.result) : null);
	const isNew = (item: ProposalItem) => /^(create|add)_/.test(item.op);
</script>

{#snippet away(address: string, text: string)}
	<a
		href={address}
		target="_blank"
		rel="noopener noreferrer nofollow"
		referrerpolicy="no-referrer"
		title={address}
		class="rounded-xs text-accent-text hover:underline"
	>
		{text}<span class="sr-only"> ({t('sources.newTab')})</span>
	</a>
{/snippet}

{#snippet fields(item: ProposalItem, at: string)}
	{const shown = $derived(details(item))}
	{#if shown.length}
		<dl class="mt-0.5 flex flex-col gap-0.5 text-xs leading-5 text-muted">
			{#each shown as f, n (n)}
				<div class="flex gap-1.5">
					<dt class="shrink-0">{fieldName(f.field)}:</dt>
					<dd class="min-w-0 [overflow-wrap:anywhere] text-fg">
						{#if f.from !== undefined}
							<span class="text-muted line-through decoration-line-strong">
								{fieldValue(f.field, f.from, currency(item))}
							</span>
							<span aria-hidden="true" class="text-subtle">→</span>
							<span class="sr-only">{t('value.arrow')}</span>
						{/if}
						{#if f.field === 'website' && /^https?:\/\//i.test(String(f.to))}
							{@render away(String(f.to), String(f.to))}
						{:else}
							{fieldValue(f.field, f.to, currency(item))}
						{/if}
						{#if f.source}
							{const from = $derived(sourceText(f.source))}
							<span class="text-muted">
								· {from.text}
								{#if from.link}{@render away(from.link, host(from.link))}{/if}
							</span>
						{/if}
					</dd>
				</div>
			{/each}
		</dl>
	{/if}
	{#each item.texts ?? [] as text (text.field)}
		{const key = $derived(`${at}/${text.field}`)}
		<details
			class="group/text mt-1"
			bind:open={
				() => unfolded.get(key) ?? proposal.items.length === 1, (on) => unfolded.set(key, on)
			}
		>
			<summary
				class="flex min-h-6 list-none items-center gap-1 text-xs text-muted hover:text-fg touch:min-h-10"
			>
				<ChevronRight
					size={12}
					class="transition-transform group-open/text:rotate-90"
					aria-hidden="true"
				/>
				{text.old ? t('card.diff') : fieldName(text.field)}
			</summary>
			<div
				class="proposal-text mt-1 max-h-72 overflow-y-auto rounded-md border border-line bg-canvas py-2"
			>
				{#if text.old}
					<DiffView before={text.old} after={text.new} />
				{:else}
					<p class="px-3 text-[0.8125rem] leading-5 [overflow-wrap:anywhere] whitespace-pre-wrap">
						{text.new}
					</p>
				{/if}
			</div>
		</details>
	{/each}
	{#if item.state === 'kept' || (item.state === 'failed' && open)}
		<p class="mt-0.5 text-xs {open ? 'text-danger-text' : 'text-warning-text'}" title={item.note}>
			{open ? t('card.here') : keptText(item.note)}
		</p>
	{/if}
{/snippet}

<section
	class="overflow-hidden rounded-xl border bg-surface shadow-xs {open
		? 'border-accent'
		: 'border-line'}"
	aria-label={proposal.summary}
	data-state={proposal.state}
>
	<div class={faded ? 'opacity-60' : ''}>
		<header
			class="border-b border-line px-3.5 py-2.5 {open ? 'bg-accent-soft/60' : 'bg-sunken/60'}"
		>
			<h3 class="text-sm leading-5 font-semibold [overflow-wrap:anywhere] text-fg">
				{proposal.summary}
			</h3>
			{#if proposal.items.length > 1}
				<p class="text-xs text-muted">{t('card.title', { count: proposal.items.length })}</p>
			{/if}
		</header>
		<ul class="flex flex-col divide-y divide-line px-3.5">
			{#each list as g, i (i)}
				{const Icon = $derived(isNew(g.items[0]) ? Plus : Pencil)}
				{const link = $derived(g.single ? (made(g.items[0]) ?? href(g.items[0].target)) : null)}
				<li class="flex gap-2 py-2.5">
					<Icon size={14} class="mt-[3px] shrink-0 text-accent-text" aria-hidden="true" />
					<div class="min-w-0 flex-1">
						<p class="text-[0.8125rem] leading-5 font-medium [overflow-wrap:anywhere] text-fg">
							{#if link}
								<a href={link} class="rounded-xs hover:underline">{g.title}</a>
							{:else}
								{g.title}
							{/if}
						</p>
						{#if g.single}
							{@render fields(g.items[0], String(i))}
						{:else}
							<ul class="mt-1 flex flex-col gap-1">
								{#each g.items as item, j (j)}
									{const to = $derived(made(item))}
									<li class="text-[0.8125rem] leading-5">
										<span class="[overflow-wrap:anywhere] text-fg">
											{#if to}
												<a href={to} class="rounded-xs hover:underline">{item.title}</a>
											{:else}
												{item.title}
											{/if}
										</span>
										{@render fields(item, `${i}.${j}`)}
									</li>
								{/each}
							</ul>
						{/if}
					</div>
				</li>
			{/each}
		</ul>
	</div>
	{#each warnings as w, i (i)}
		<p
			class="flex gap-2 border-t border-line bg-warning-soft px-3.5 py-2 text-xs text-warning-text"
		>
			<TriangleAlert size={14} class="mt-px shrink-0" aria-hidden="true" />
			<span class="min-w-0 [overflow-wrap:anywhere]">{w}</span>
		</p>
	{/each}
	<footer class="border-t border-line px-3.5 pt-2 pb-3">
		<p
			role="status"
			class="flex min-h-5 items-start gap-1.5 text-xs leading-5 {failed
				? 'text-danger-text'
				: proposal.state === 'applied'
					? 'text-success-text'
					: 'text-muted'}"
			title={proposal.error}
		>
			{#if failed}
				<CircleAlert size={13} class="mt-[3px] shrink-0" aria-hidden="true" />
				<span class="min-w-0">
					{failed}
				</span>
			{:else}
				{#if proposal.state === 'applied'}
					<Check size={13} strokeWidth={2.6} class="mt-[3px] shrink-0" aria-hidden="true" />
				{/if}
				{off ? t('card.off') : stateText(proposal)}
			{/if}
		</p>
		<!-- Two places for buttons that stay: a second tap hits nothing else than the first. -->
		<div class="mt-1.5 grid grid-cols-2 gap-2">
			{#if proposal.state === 'applied'}
				<Button
					icon={Undo2}
					loading={busy}
					disabled={chat.acting !== null}
					onclick={() => void chat.act(proposal, 'undo')}
				>
					{t('common.undo')}
				</Button>
			{:else}
				{#if off && session.user?.admin}
					<!-- Only an admin can make it possible again: the way there, in one click. -->
					<Button variant="secondary" href="/settings#assistant-admin">
						{t('action.settings')}
					</Button>
				{:else}
					<Button
						variant="primary"
						loading={busy}
						disabled={!open || off || chat.acting !== null}
						onclick={() => void chat.act(proposal, 'apply')}
					>
						{failed && open ? t('card.again') : t('card.apply')}
					</Button>
				{/if}
				<Button
					variant="ghost"
					disabled={!open || chat.acting !== null}
					onclick={() => void chat.act(proposal, 'discard')}
				>
					{t('card.discard')}
				</Button>
			{/if}
		</div>
	</footer>
</section>

<style>
	/* The comparison is made for a page of the wiki; here it is a detail. */
	.proposal-text :global(div) {
		font-size: 0.8125rem;
		line-height: 1.25rem;
	}
</style>
