<script lang="ts">
	/**
	 * The description: read, tick its checkboxes, or edit it. What is typed is kept as a draft in
	 * the browser until it is saved or thrown away; a change from someone else in the meantime is
	 * shown and never overwrites the text in the editor.
	 */
	import { AlignLeft, Pencil } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import type { Task } from '$lib/api';
	import { Button, toast } from '$lib/components/ui';
	import { Markdown, MarkdownEditor, createUploader } from '$lib/features/markdown';
	import { t as core } from '$lib/i18n/index.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { dropDraft, keepDraft, readDraft } from './drafts';
	import { t } from './messages';
	import Notice from './Notice.svelte';
	import { usePanel } from './panel.svelte';

	let { task }: { task: Task } = $props();
	const panel = usePanel();
	const FIELD = 'description';

	let text = $state('');
	/** The saved text this edit started from. */
	let base = $state('');
	let uploading = $state(false);
	let restored = $state(false);
	let showTheirs = $state(false);
	let saving = $state(false);
	const editing = $derived(panel.editingDescription && panel.canEdit);
	const conflict = $derived(
		editing && !saving && task.description !== base && task.description !== text
	);

	untrack(() => {
		const draft = panel.canEdit ? readDraft(task.id, FIELD) : null;
		if (!draft) return;
		if (draft.text === task.description) return dropDraft(task.id, FIELD);
		text = draft.text;
		base = draft.base;
		restored = true;
		panel.editingDescription = true;
	});

	let wasEditing = untrack(() => panel.editingDescription);
	$effect.pre(() => {
		const now = editing;
		untrack(() => {
			if (now && !wasEditing) {
				text = task.description;
				base = task.description;
				showTheirs = false;
			}
			wasEditing = now;
		});
	});
	// Nothing typed yet: simply follow what others save.
	$effect.pre(() => {
		const theirs = task.description;
		untrack(() => {
			if (editing && !saving && text === base && theirs !== base) text = base = theirs;
		});
	});
	$effect(() => {
		// While a file uploads the text holds a placeholder that would mean nothing later.
		if (editing && !uploading) keepDraft(task.id, FIELD, text, base);
	});

	function close() {
		panel.editingDescription = false;
		restored = false;
		showTheirs = false;
	}

	function cancel() {
		const lost = text;
		const from = base;
		close();
		dropDraft(task.id, FIELD);
		if (lost === from) return;
		toast.info(t('description.discarded'), {
			action: {
				label: core('common.undo'),
				run: () => {
					wasEditing = true;
					text = lost;
					base = from;
					panel.editingDescription = true;
				}
			}
		});
	}

	async function save() {
		if (saving || uploading) return;
		const id = task.id;
		if (text === task.description) {
			close();
			return dropDraft(id, FIELD);
		}
		saving = true;
		const sent = text;
		// The draft stays until the server has the text.
		const ok = await panel.detail.update({ description: sent });
		saving = false;
		if (!ok) return;
		if (text === sent) {
			close();
			dropDraft(id, FIELD);
		} else base = sent;
	}

	function takeTheirs() {
		text = base = task.description;
		restored = false;
		showTheirs = false;
	}

	async function tickBox(description: string) {
		if (!(await panel.detail.update({ description }))) throw new Error('not saved');
	}

	/** A double click on plain text edits it; links, boxes and pictures keep their own clicks. */
	function ondblclick(e: MouseEvent) {
		if (!panel.canEdit || viewport.isTouch) return;
		if ((e.target as Element).closest('a, button, input, summary, pre')) return;
		window.getSelection()?.removeAllRanges();
		panel.editingDescription = true;
	}
</script>

{#if editing}
	<section aria-label={t('description.title')} class="flex flex-col gap-2">
		{#if restored}
			<Notice
				tone="info"
				text={t('description.restored')}
				actions={[{ label: t('description.discard'), run: cancel }]}
			/>
		{/if}
		{#if conflict}
			<!-- In view however long the text is. -->
			<div class="sticky top-0 z-10 rounded-b-md bg-surface pt-2">
				<Notice
					tone="warning"
					text={t('description.conflict')}
					actions={[
						{
							label: showTheirs ? t('description.hideTheirs') : t('description.showTheirs'),
							run: () => (showTheirs = !showTheirs)
						},
						{ label: t('description.takeTheirs'), run: takeTheirs }
					]}
				>
					{#if showTheirs}
						<div
							class="mt-2 max-h-72 overflow-y-auto rounded-md border border-line bg-surface p-3 text-fg"
						>
							<Markdown source={task.description} size="sm" />
						</div>
					{/if}
				</Notice>
			</div>
		{/if}
		<MarkdownEditor
			bind:value={text}
			bind:uploading
			aria-label={t('description.title')}
			placeholder={t('description.placeholder')}
			upload={createUploader(task.project_id, task.id)}
			rows={6}
			autofocus={!restored}
			onsubmit={save}
			oncancel={cancel}
		>
			{#snippet actions()}
				<Button size="sm" variant="ghost" onclick={cancel}>{core('common.cancel')}</Button>
				<Button size="sm" variant="primary" disabled={uploading} loading={saving} onclick={save}>
					{conflict ? t('description.saveAnyway') : core('common.save')}
				</Button>
			{/snippet}
		</MarkdownEditor>
	</section>
{:else if task.description.trim()}
	<section aria-label={t('description.title')}>
		<!-- A shortcut for the mouse; the button below is the way for everyone. -->
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div {ondblclick}>
			<Markdown source={task.description} onchange={panel.canEdit ? tickBox : undefined} />
		</div>
		{#if panel.canEdit}
			<Button
				size="sm"
				variant="ghost"
				icon={Pencil}
				class="mt-1 -ml-2.5"
				aria-label="{t('description.title')}: {core('common.edit')}"
				onclick={() => (panel.editingDescription = true)}
			>
				{core('common.edit')}
			</Button>
		{/if}
	</section>
{:else if panel.canEdit}
	<button
		type="button"
		class="-mx-2 flex h-9 w-[calc(100%+1rem)] items-center gap-2 rounded-md px-2 text-left text-sm text-subtle transition-colors hover:bg-hover hover:text-muted touch:h-11"
		onclick={() => (panel.editingDescription = true)}
	>
		<AlignLeft size={15} aria-hidden="true" />
		{t('description.add')}
	</button>
{/if}
