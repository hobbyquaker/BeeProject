<script lang="ts">
	/** A new page: `/wiki?new`, with `parent`, `title` or `idea` (a first text to fill in). */
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page as route } from '$app/state';
	import { api } from '$lib/api';
	import { Button } from '$lib/components/ui';
	import { formatRelative } from '$lib/i18n/index.svelte';
	import { dropDraft, NEW_PAGE, readDraft } from './drafts';
	import { ideaById } from './ideas';
	import { t } from './messages';
	import Notice from './Notice.svelte';
	import PageEditor, { type EditorResult, type EditorStart } from './PageEditor.svelte';
	import { pageHref } from './text';
	import { wiki } from './wiki.svelte';

	const query = $derived(route.url.searchParams);
	const parent = $derived(query.get('parent') ?? '');
	const idea = $derived(ideaById(query.get('idea')));
	const title = $derived(query.get('title') ?? (idea ? t(`idea.${idea.id}`) : ''));
	/** One draft for each place a page can be started from. */
	const draftKey = $derived([NEW_PAGE, parent, title].join('/'));

	const fresh = (): EditorStart => ({
		title,
		body: idea ? t(`idea.${idea.id}Body`) : '',
		base: null,
		parent
	});
	let start = $state.raw<EditorStart | null>(null);
	let restoredAt = $state<number | null>(null);
	let round = $state(0);

	$effect(() => {
		const key = draftKey;
		untrack(() => {
			const draft = readDraft(key);
			start = draft
				? { title: draft.title, body: draft.body, base: null, parent: draft.parent ?? parent }
				: fresh();
			restoredAt = draft?.at ?? null;
			round++;
		});
	});

	async function save(result: EditorResult): Promise<boolean> {
		const made = await api.wiki.create({
			parent_path: result.parent,
			title: result.title,
			body: result.body
		});
		await wiki.load();
		await goto(pageHref(made.path), { replace: true });
		return true;
	}
	function startOver() {
		start = fresh();
		restoredAt = null;
		round++;
		const key = draftKey;
		// The editor that closes keeps its text once more.
		setTimeout(() => dropDraft(key), 0);
	}
</script>

<svelte:head><title>{t('action.new')} · Wiki · BeeProject</title></svelte:head>

{#if start}
	{#key round}
		<PageEditor
			{start}
			{draftKey}
			onsave={save}
			onclose={() => goto(parent ? pageHref(parent) : '/wiki', { replace: true })}
		>
			{#snippet notice()}
				{#if restoredAt}
					<Notice>
						{t('draft.restored', { when: formatRelative(new Date(restoredAt)) })}
						{#snippet actions()}
							<Button size="sm" variant="ghost" onclick={startOver}>{t('draft.startOver')}</Button>
						{/snippet}
					</Notice>
				{/if}
			{/snippet}
		</PageEditor>
	{/key}
{/if}
