<script lang="ts">
	/** One comment; its author can edit it in place. */
	import { Ellipsis, Pencil, Trash2 } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import type { Comment, Id } from '$lib/api';
	import { Avatar, Button, confirm, IconButton, Menu, MenuItem, Tooltip } from '$lib/components/ui';
	import { createUploader, Markdown, MarkdownEditor } from '$lib/features/markdown';
	import { formatDateTime, formatRelative, t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { dropDraft, keepDraft, readDraft } from './drafts';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';

	let { comment, projectId, now }: { comment: Comment; projectId: Id; now: Date } = $props();
	const panel = usePanel();

	const mine = $derived(session.isMe(comment.author.id) && panel.canEdit);
	const canDelete = $derived(mine || currentProject.isOwner);
	const field = untrack(() => `comment-${comment.id}`);
	const taskId = untrack(() => comment.task_id);

	const draft = untrack(() => (mine ? readDraft(taskId, field) : null));
	let editing = $state(!!draft);
	let text = $state(draft?.text ?? '');
	let uploading = $state(false);
	let saving = $state(false);
	$effect(() => {
		if (editing && !uploading) keepDraft(taskId, field, text, comment.body);
	});

	function edit() {
		text = comment.body;
		editing = true;
	}
	function close() {
		editing = false;
		dropDraft(taskId, field);
	}
	async function save() {
		if (saving || uploading || !text.trim()) return;
		if (text === comment.body) return close();
		saving = true;
		const ok = await panel.detail.editComment(comment.id, text);
		saving = false;
		if (ok) close();
	}
	async function remove() {
		const ok = await confirm({
			title: t('comment.deleteTitle'),
			danger: true,
			confirmLabel: core('common.delete')
		});
		if (ok) await panel.detail.removeComment(comment.id);
	}
	async function tickBox(body: string) {
		if (!(await panel.detail.editComment(comment.id, body))) throw new Error('not saved');
	}
</script>

<article class="flex gap-3" aria-label={t('comment.actions', { name: comment.author.name })}>
	<Avatar user={comment.author} size="md" class="max-sm:hidden" />
	<div class="min-w-0 flex-1 rounded-xl border border-line bg-surface">
		<header
			class="flex min-h-9 items-center gap-2 border-b border-line bg-sunken/60 py-0.5 pr-1 pl-3 text-[0.8125rem] first:rounded-t-xl"
		>
			<Avatar user={comment.author} size="xs" class="sm:hidden" />
			<span class="truncate font-semibold text-fg">{comment.author.name}</span>
			<Tooltip text={formatDateTime(comment.created_at)}>
				<time datetime={comment.created_at} class="shrink-0 text-muted">
					{formatRelative(comment.created_at, now)}
				</time>
			</Tooltip>
			{#if comment.edited}
				<Tooltip text={t('comment.editedAt', { date: formatDateTime(comment.updated_at) })}>
					<span class="shrink-0 text-subtle">· {t('comment.edited')}</span>
				</Tooltip>
			{/if}
			{#if canDelete && !editing}
				<div class="ml-auto">
					<Menu align="end">
						{#snippet trigger(props)}
							<IconButton
								{...props}
								icon={Ellipsis}
								size="sm"
								label={core('common.more')}
								tooltip={false}
							/>
						{/snippet}
						{#if mine}
							<MenuItem icon={Pencil} onselect={edit}>{core('common.edit')}</MenuItem>
						{/if}
						<MenuItem icon={Trash2} danger onselect={() => void remove()}>
							{core('common.delete')}
						</MenuItem>
					</Menu>
				</div>
			{/if}
		</header>
		{#if editing}
			<div class="p-2">
				<MarkdownEditor
					bind:value={text}
					bind:uploading
					aria-label={t('comment.label')}
					upload={createUploader(projectId)}
					rows={3}
					autofocus={!draft}
					onsubmit={save}
					oncancel={close}
				>
					{#snippet actions()}
						<Button size="sm" variant="ghost" onclick={close}>{core('common.cancel')}</Button>
						<Button
							size="sm"
							variant="primary"
							disabled={uploading || !text.trim()}
							loading={saving}
							onclick={save}
						>
							{core('common.save')}
						</Button>
					{/snippet}
				</MarkdownEditor>
			</div>
		{:else}
			<div class="px-3 py-2.5">
				<Markdown source={comment.body} size="sm" onchange={mine ? tickBox : undefined} />
			</div>
		{/if}
	</div>
</article>
