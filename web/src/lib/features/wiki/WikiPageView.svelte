<script lang="ts">
	/**
	 * A page of the wiki: reading, `?edit` and `?history`. Loads it, follows changes by others and
	 * renames, and holds what the three have in common.
	 */
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page as route } from '$app/state';
	import {
		api,
		isApiError,
		type WikiConflict,
		type WikiPage,
		type WikiPageRevision
	} from '$lib/api';
	import { Button, EmptyState, ErrorState, Skeleton, toast } from '$lib/components/ui';
	import { formatRelative, t as core } from '$lib/i18n/index.svelte';
	import { onLive, onLiveReconnect } from '$lib/stores/live.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { undelete } from './actions';
	import Conflict from './Conflict.svelte';
	import { dropDraft, moveDraft, readDraft } from './drafts';
	import History from './History.svelte';
	import { t } from './messages';
	import Notice from './Notice.svelte';
	import PageEditor, { type EditorResult, type EditorStart } from './PageEditor.svelte';
	import Reader from './Reader.svelte';
	import { authorName, newPageHref, pageHref } from './text';
	import { parentPath } from './tree';
	import { wiki } from './wiki.svelte';

	let { path }: { path: string } = $props();

	const mode = $derived(
		route.url.searchParams.has('edit')
			? 'edit'
			: route.url.searchParams.has('history')
				? 'history'
				: 'read'
	);

	let page = $state.raw<WikiPage | null>(null);
	let error = $state.raw<unknown>(null);
	let slow = $state(false);
	/** The last entry in the history of a page that is not there any more. */
	let deleted = $state.raw<WikiPageRevision | null>(null);
	let ctl: AbortController | undefined;

	$effect(() => {
		const wanted = path;
		untrack(() => {
			if (page?.path !== wanted) void load(wanted);
		});
	});
	$effect(() => () => ctl?.abort());

	async function load(wanted: string, quiet = false) {
		ctl?.abort();
		const mine = (ctl = new AbortController());
		if (!quiet) {
			slow = false;
			setTimeout(() => {
				if (ctl === mine && !mine.signal.aborted && page?.path !== wanted) slow = true;
			}, 200);
		}
		try {
			const got = await api.wiki.page(wanted, { signal: mine.signal });
			if (mine.signal.aborted) return;
			error = null;
			deleted = null;
			page = got;
			if (got.path !== wanted) await follow(wanted, got.path);
		} catch (e) {
			if (mine.signal.aborted) return;
			if (quiet && !isApiError(e, 'not_found')) return; // what is on screen stays
			page = null;
			error = e;
			if (isApiError(e, 'not_found')) {
				const last = await api.wiki.history(wanted, { limit: 1 }).catch(() => []);
				if (!mine.signal.aborted && last[0]?.change === 'deleted') deleted = last[0];
			}
		} finally {
			if (ctl === mine) slow = false;
		}
	}

	/** The page has another path now: the address follows without a new entry in the history. */
	async function follow(from: string, to: string) {
		moveDraft(from, to);
		wiki.followed(from, to);
		await goto(pageHref(to) + route.url.search + route.url.hash, { replace: true, reset: false });
	}

	// ---- Changes by others -------------------------------------------------------------------

	/** Somebody saved the page while it is being edited here; `name` is null for oneself. */
	let changed = $state.raw<{ name: string | null; revision: string } | null>(null);
	let gone = $state(false);
	let busy = false;
	let soon: ReturnType<typeof setTimeout> | undefined;
	$effect(() => () => clearTimeout(soon));

	const byWhom = (p: WikiPage) => ({
		name: session.isMe(p.updated_by?.id) ? null : (p.updated_by?.name ?? '?'),
		revision: p.revision
	});

	onLive('wiki.updated', (e) => {
		if (!page) {
			// Brought back by somebody, or written just now.
			if (e.path === path && !e.deleted) void load(path);
			return;
		}
		const same = e.path === page.path || e.old_path === page.path;
		if (mode === 'edit') {
			if (!same || busy || e.revision === page.revision) return;
			if (e.deleted) gone = true;
			else void warn();
			return;
		}
		if (same && !e.deleted && e.path !== page.path) {
			void load(page.path, true);
			return;
		}
		refreshSoon();
	});
	onLive('wiki.tree_changed', refreshSoon);
	onLiveReconnect(() => (mode === 'edit' ? void warn() : refreshSoon()));

	/** Backlinks and breadcrumbs change with other pages, so any change is a reason to look. */
	function refreshSoon() {
		clearTimeout(soon);
		soon = setTimeout(() => {
			if (page && mode !== 'edit' && !checks) void load(page.path, true);
		}, 200);
	}

	async function warn() {
		const now = await api.wiki.page(path).catch(() => null);
		if (!now || busy || mode !== 'edit' || now.revision === start?.base?.revision) return;
		gone = false;
		changed = byWhom(now);
	}

	// ---- Checklists --------------------------------------------------------------------------

	/** Clicks that are being saved, one after the other. */
	let checks = 0;
	let queue: Promise<unknown> = Promise.resolve();
	function check(body: string): Promise<unknown> {
		const at = page!.path;
		checks++;
		const job = queue.then(async () => {
			try {
				const base = page?.path === at ? page.revision : (await api.wiki.page(at)).revision;
				const saved = await api.wiki.update(at, { body, base_revision: base });
				if (page?.path !== at) return;
				// More clicks are waiting: they bring their own text.
				page = checks > 1 ? { ...page, revision: saved.revision } : saved;
			} catch (e) {
				toast.error(isApiError(e, 'conflict') ? core('error.conflict') : e);
				refreshSoon();
				throw e;
			} finally {
				checks--;
			}
		});
		queue = job.catch(() => {});
		return job;
	}

	// ---- Editing -----------------------------------------------------------------------------

	let start = $state.raw<EditorStart | null>(null);
	let restoredAt = $state<number | null>(null);
	let conflict = $state.raw<{ mine: EditorResult; theirs: WikiPage } | null>(null);
	let byHand = $state(false);
	/** Counts up to begin the editor anew. */
	let round = $state(0);

	$effect(() => {
		const editing = mode === 'edit' && page?.path === path;
		untrack(() => {
			if (editing && !start) begin();
			else if (mode !== 'edit') reset();
		});
	});

	function reset() {
		start = null;
		conflict = null;
		changed = null;
		restoredAt = null;
		gone = false;
		byHand = false;
	}
	function begin(fresh = false) {
		if (!page) return;
		const base = { revision: page.revision, title: page.title, body: page.body };
		const draft = fresh ? null : readDraft(page.path);
		reset();
		start = draft?.base
			? { title: draft.title, body: draft.body, note: draft.note, base: draft.base }
			: { title: page.title, body: page.body, base };
		restoredAt = draft?.base ? draft.at : null;
		// The draft can be older than the page.
		if (draft?.base && draft.base.revision !== page.revision) changed = byWhom(page);
		round++;
	}
	async function startOver() {
		if (!page) return;
		const at = page.path;
		await load(at, true);
		begin(true);
		// The editor that just closed has kept its text once more.
		dropDraft(at);
	}

	const leave = (to = path) => goto(pageHref(to), { replace: true });

	/** Save against a revision. False when it collides with what somebody else saved. */
	async function save(mine: EditorResult, base: { revision: string; title: string; body: string }) {
		if (!page) return false;
		const at = page.path;
		if (mine.title === base.title && mine.body === base.body) {
			dropDraft(at);
			await leave();
			void load(at, true);
			return true;
		}
		busy = true;
		try {
			const saved = await api.wiki.update(at, {
				title: mine.title === base.title ? undefined : mine.title,
				body: mine.body,
				base_revision: base.revision,
				message: mine.note || undefined
			});
			page = saved;
			dropDraft(at);
			wiki.followed(at, saved.path);
			void wiki.load();
			await leave(saved.path);
			if (saved.merged) toast.success(t('edit.merged'), { description: t('edit.mergedHint') });
			return true;
		} catch (e) {
			if (isApiError(e, 'conflict')) {
				const theirs = (e.body as WikiConflict | undefined)?.current;
				if (theirs) {
					conflict = { mine, theirs };
					return false;
				}
			}
			if (isApiError(e, 'conflict') || isApiError(e, 'not_found')) {
				gone = true;
				throw new Error(t('edit.gone'), { cause: e });
			}
			if (isApiError(e, 'too_large')) throw new Error(t('edit.tooBig'), { cause: e });
			throw e;
		} finally {
			busy = false;
		}
	}

	async function saveMerged(text: { title: string; body: string }) {
		if (!conflict) return;
		const { mine, theirs } = conflict;
		await save({ ...mine, ...text }, theirs);
	}
	function editByHand(text: { title: string; body: string }) {
		if (!conflict) return;
		const { mine, theirs } = conflict;
		start = {
			...text,
			note: mine.note,
			base: { revision: theirs.revision, title: theirs.title, body: theirs.body }
		};
		conflict = null;
		changed = null;
		restoredAt = null;
		byHand = true;
		round++;
	}
	function backToEditor() {
		if (!conflict || !start) return;
		start = { ...start, ...conflict.mine };
		conflict = null;
		round++;
	}
	/** The page was deleted while somebody wrote: the text becomes a new page. */
	async function saveAsNew(text: { title: string; body: string }) {
		if (!page) return;
		const at = page.path;
		const parent = parentPath(at);
		const made = await api.wiki.create({
			parent_path: wiki.index.has(parent) ? parent : '',
			title: text.title,
			body: text.body
		});
		page = made;
		dropDraft(at);
		void wiki.load();
		await leave(made.path);
	}
	async function saveEdited(result: EditorResult): Promise<boolean> {
		if (!gone) return save(result, start!.base!);
		busy = true;
		try {
			await saveAsNew(result);
			return true;
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head>
	<title>{page ? `${page.title} · Wiki` : 'Wiki'} · BeeProject</title>
</svelte:head>

{#snippet notice()}
	{#if gone}
		<Notice tone="warning">{t('edit.gone')} {t('edit.goneHint')}</Notice>
	{:else if changed}
		<Notice>
			{changed.name ? t('edit.changedBy', { name: changed.name }) : t('edit.changedElsewhere')}
			{#snippet actions()}
				<Button
					size="sm"
					variant="ghost"
					href={pageHref(path, `history&rev=${changed?.revision}`)}
					target="_blank"
				>
					{t('edit.showChange')}
				</Button>
			{/snippet}
		</Notice>
	{/if}
	{#if byHand}
		<Notice>{t('conflict.byHandHint')}</Notice>
	{:else if restoredAt}
		<Notice>
			{t('draft.restored', { when: formatRelative(new Date(restoredAt)) })}
			{#snippet actions()}
				<Button size="sm" variant="ghost" onclick={startOver}>{t('draft.startOver')}</Button>
			{/snippet}
		</Notice>
	{/if}
{/snippet}

{#if mode === 'history' && (page || deleted)}
	<History
		path={page?.path ?? path}
		title={page?.title ?? deleted?.title ?? ''}
		current={page}
		onrestored={(p) => {
			page = p;
			void wiki.load();
		}}
	/>
{:else if page}
	{#if mode === 'edit'}
		{#if conflict && start?.base}
			<Conflict
				base={start.base}
				mine={conflict.mine}
				theirs={conflict.theirs}
				onsave={saveMerged}
				onedit={editByHand}
				oncancel={backToEditor}
			/>
		{:else if start}
			{#key round}
				<PageEditor
					{start}
					draftKey={page.path}
					saveLabel={gone ? t('edit.goneAction') : undefined}
					onsave={saveEdited}
					onclose={async () => {
						const at = page?.path;
						await leave();
						if (at) void load(at, true);
					}}
					{notice}
				/>
			{/key}
		{/if}
	{:else}
		<Reader {page} oncheck={check} />
	{/if}
{:else if deleted}
	<EmptyState
		title={t('page.deleted')}
		description={t('page.deletedBy', {
			name: authorName(deleted),
			when: formatRelative(deleted.created_at)
		})}
	>
		<Button variant="primary" onclick={() => undelete(path, true, deleted?.revision)}>
			{t('page.restore')}
		</Button>
		<Button href={pageHref(path, 'history')}>{t('action.history')}</Button>
	</EmptyState>
{:else if isApiError(error, 'not_found')}
	<EmptyState title={t('page.missing')} description={t('page.missingHint')}>
		<Button variant="primary" href="/wiki">{t('page.toOverview')}</Button>
		<Button href={newPageHref(wiki.index.has(parentPath(path)) ? parentPath(path) : '')}>
			{t('page.create')}
		</Button>
	</EmptyState>
{:else if error}
	<ErrorState {error} onretry={() => load(path)} />
{:else if slow}
	<div class="mx-auto flex max-w-[46rem] flex-col gap-4 px-4 pt-6 sm:px-8" aria-busy="true">
		<Skeleton class="h-4 w-40" />
		<Skeleton class="mt-2 h-9 w-72" />
		<Skeleton class="h-4 w-56" />
		<Skeleton class="mt-6 h-4 w-full" />
		<Skeleton class="h-4 w-full" />
		<Skeleton class="h-4 w-2/3" />
	</div>
{/if}
