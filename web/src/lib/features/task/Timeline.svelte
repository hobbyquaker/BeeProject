<script lang="ts">
	/** Comments and history as one story, oldest first, with the field for the next comment. */
	import {
		ArrowRightLeft,
		CalendarDays,
		CircleDot,
		GitFork,
		HardHat,
		ListTree,
		MessageSquare,
		Paperclip,
		Pencil,
		Plus,
		Repeat,
		Scale,
		ShoppingCart,
		SignalHigh,
		Tag,
		UserRound
	} from '@lucide/svelte';
	import { tick, untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import type { Activity, ActivityKind, Task } from '$lib/api';
	import {
		Avatar,
		Button,
		SegmentedControl,
		Skeleton,
		Tooltip,
		type IconComponent
	} from '$lib/components/ui';
	import { createUploader, MarkdownEditor } from '$lib/features/markdown';
	import { formatDateTime, formatRelative, t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { buildTimeline, describe, foldChanges, type TimelineFilter } from './activity';
	import CommentCard from './CommentCard.svelte';
	import { dropDraft, keepDraft, readDraft } from './drafts';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';

	let { task }: { task: Task } = $props();
	const panel = usePanel();
	const detail = $derived(panel.detail);
	const uid = $props.id();

	let filter = $state<TimelineFilter>('all');
	const entries = $derived(buildTimeline(detail.comments ?? [], detail.activity ?? [], filter));
	const unfolded = new SvelteSet<string>();

	// "5 minutes ago" gets older while the panel is open.
	let now = $state.raw(new Date());
	$effect(() => {
		const timer = setInterval(() => (now = new Date()), 60_000);
		return () => clearInterval(timer);
	});
	$effect(() => {
		void detail.activity;
		void detail.comments;
		now = new Date();
	});

	const icons: Partial<Record<ActivityKind, IconComponent>> = {
		task_created: Plus,
		title_changed: Pencil,
		description_changed: Pencil,
		status_changed: CircleDot,
		priority_changed: SignalHigh,
		assignee_changed: UserRound,
		planned_start_changed: CalendarDays,
		due_date_changed: CalendarDays,
		repeat_changed: Repeat,
		label_added: Tag,
		label_removed: Tag,
		parent_changed: ArrowRightLeft,
		dependency_added: GitFork,
		dependency_removed: GitFork,
		option_dependency_added: GitFork,
		option_dependency_removed: GitFork,
		decision_dependency_added: GitFork,
		decision_dependency_removed: GitFork,
		subtask_added: ListTree,
		attachment_added: Paperclip,
		attachment_removed: Paperclip,
		comment_added: MessageSquare
	};
	function icon(kind: ActivityKind): IconComponent {
		if (kind.startsWith('shopping')) return ShoppingCart;
		if (kind.startsWith('decision')) return Scale;
		if (kind.startsWith('commission')) return HardHat;
		return icons[kind] ?? CircleDot;
	}

	// ── writing ──
	const FIELD = 'comment';
	const taskId = untrack(() => task.id);
	let text = $state(untrack(() => readDraft(taskId, FIELD)?.text ?? ''));
	let uploading = $state(false);
	let sending = $state(false);
	/** A kept draft shows itself without taking the focus. */
	const kept = untrack(() => text !== '');
	if (kept) panel.composing = true;
	let box = $state<HTMLElement>();
	$effect(() => {
		if (!uploading) keepDraft(taskId, FIELD, text);
	});

	async function send() {
		const body = text.trim();
		if (!body || sending || uploading) return;
		sending = true;
		const ok = await detail.addComment(body);
		sending = false;
		if (!ok) return;
		text = '';
		dropDraft(taskId, FIELD);
		panel.composing = false;
		if (filter === 'history') filter = 'all';
		await tick();
		// Only bring the new comment into view; do not jump when it already is.
		box?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
	}
</script>

{#snippet change(a: Activity)}
	{const Icon = $derived(icon(a.kind))}
	<li class="flex gap-3 text-[0.8125rem] leading-5 text-muted">
		<span class="flex h-5 w-5 shrink-0 items-center justify-center text-subtle sm:mr-1.5 sm:ml-1.5">
			<Icon size={14} strokeWidth={1.9} aria-hidden="true" />
		</span>
		<p class="min-w-0 flex-1 break-words">
			{#each describe(a, currentProject.currency) as part, i (i)}{#if part.strong}<span
						class="font-medium text-fg"
					>
						{part.text}
					</span>{:else}{part.text}{/if}{/each}{#if a.data.via === 'assistant'}
				<span class="text-subtle">({t('a.viaAssistant')})</span>
			{/if}
			<Tooltip text={formatDateTime(a.created_at)}>
				<time datetime={a.created_at} class="ml-1 whitespace-nowrap text-subtle">
					{formatRelative(a.created_at, now)}
				</time>
			</Tooltip>
		</p>
	</li>
{/snippet}

<section aria-labelledby="{uid}-title" data-section="activity">
	<div class="mb-3 flex min-h-8 flex-wrap items-center justify-between gap-2">
		<h3 id="{uid}-title" class="text-sm font-semibold text-fg">{t('activity.title')}</h3>
		{#if detail.comments?.length || filter !== 'all'}
			<SegmentedControl
				bind:value={filter}
				size="sm"
				label={t('activity.filter')}
				options={[
					{ value: 'all', label: t('activity.all') },
					{ value: 'comments', label: t('activity.comments') },
					{ value: 'history', label: t('activity.history') }
				]}
			/>
		{/if}
	</div>

	{#if detail.comments === null}
		<div class="flex flex-col gap-3" aria-busy="true">
			<Skeleton class="h-4 w-2/3" />
			<Skeleton class="h-4 w-1/2" />
		</div>
	{:else}
		<div class="flex flex-col gap-4">
			{#each entries as entry (entry.key)}
				{#if entry.type === 'comment'}
					<CommentCard comment={entry.comment} projectId={task.project_id} {now} />
				{:else}
					{const f = $derived(
						unfolded.has(entry.key)
							? { head: entry.items, hidden: 0, tail: [] }
							: foldChanges(entry.items)
					)}
					<ul class="flex flex-col gap-2">
						{#each f.head as a (a.id)}{@render change(a)}{/each}
						{#if f.hidden}
							<li class="pl-8 sm:pl-11">
								<button
									type="button"
									class="rounded-xs text-[0.8125rem] font-medium text-accent-text hover:underline touch:py-2"
									onclick={() => unfolded.add(entry.key)}
								>
									{t('activity.more', { count: f.hidden })}
								</button>
							</li>
						{/if}
						{#each f.tail as a (a.id)}{@render change(a)}{/each}
					</ul>
				{/if}
			{:else}
				<p class="text-[0.8125rem] text-muted">{t('activity.noComments')}</p>
			{/each}
		</div>
	{/if}

	{#if panel.canEdit}
		<div bind:this={box} class="mt-5 flex scroll-mb-6 gap-3">
			<Avatar user={session.user} size="md" class="max-sm:hidden" />
			<div class="min-w-0 flex-1">
				{#if panel.composing}
					<MarkdownEditor
						bind:value={text}
						bind:uploading
						aria-label={t('comment.label')}
						placeholder={t('comment.write')}
						upload={createUploader(task.project_id)}
						rows={3}
						autofocus={!kept}
						onsubmit={send}
						oncancel={() => (panel.composing = false)}
					>
						{#snippet actions()}
							<Button size="sm" variant="ghost" onclick={() => (panel.composing = false)}>
								{core('common.close')}
							</Button>
							<Button
								size="sm"
								variant="primary"
								disabled={uploading || !text.trim()}
								loading={sending}
								onclick={send}
							>
								{t('comment.send')}
							</Button>
						{/snippet}
					</MarkdownEditor>
				{:else}
					<button
						type="button"
						class="bee-control h-9 cursor-text! truncate px-3 text-left text-sm touch:h-11 {text.trim()
							? ''
							: 'text-subtle!'}"
						onclick={() => (panel.composing = true)}
					>
						{text.trim() || t('comment.write')}
					</button>
				{/if}
			</div>
		</div>
	{/if}
</section>
