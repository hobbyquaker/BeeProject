<script lang="ts">
	/** A page to read. */
	import { ChevronDown, CornerDownRight, FileText, Link2, PencilLine } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page as route } from '$app/state';
	import type { WikiPage } from '$lib/api';
	import { Avatar, Button, EmptyState } from '$lib/components/ui';
	import { AskButton, assistantMessages } from '$lib/features/assistant';
	import { frame, inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import { formatDateTime, formatRelative } from '$lib/i18n/index.svelte';
	import { useShortcuts } from '$lib/features/shortcuts/registry.svelte';
	import { stayAt } from '$lib/utils/stayAt';
	import { copyLink } from './actions';
	import Breadcrumbs from './Breadcrumbs.svelte';
	import Contents from './Contents.svelte';
	import { dropDraft, readDraft, type PageDraft } from './drafts';
	import { t } from './messages';
	import type { Heading } from './outline';
	import PageMenu from './PageMenu.svelte';
	import Prose from './Prose.svelte';
	import { blockText, newPageHref, pageHref } from './text';
	import { wiki } from './wiki.svelte';

	interface Props {
		page: WikiPage;
		/** A box in a checklist was clicked. */
		oncheck: (body: string) => Promise<unknown>;
	}
	let { page, oncheck }: Props = $props();

	const children = $derived(wiki.index.get(page.path)?.node.children ?? []);
	const path = $derived(page.path);
	let draft = $derived<PageDraft | null>(readDraft(path));

	let headings = $state.raw<Heading[]>([]);
	let current = $state<string | null>(null);
	let root: HTMLElement | undefined;
	const contents = $derived(headings.filter((h) => h.depth < 3).length > 1);

	const scroller = () => document.getElementById('wiki-scroll');

	function follow() {
		const view = scroller();
		if (!view || !root) return;
		const line = view.getBoundingClientRect().top + 110;
		const list = [...root.querySelectorAll<HTMLElement>('.md > [id]:is(h1, h2, h3, h4, h5, h6)')];
		let found: string | null = null;
		for (const h of list) {
			if (h.getBoundingClientRect().top > line) break;
			found = h.id;
		}
		// The last sections may be too short to reach the line.
		if (view.scrollTop > 0 && view.scrollTop + view.clientHeight >= view.scrollHeight - 4)
			found = list.at(-1)?.id ?? found;
		current = found ?? list[0]?.id ?? null;
	}
	onMount(() => {
		const view = scroller();
		view?.addEventListener('scroll', follow, { passive: true });
		return () => view?.removeEventListener('scroll', follow);
	});

	let jumped = '';
	let stop: (() => void) | undefined;
	onMount(() => () => stop?.());
	function onoutline(found: Heading[], el: HTMLElement) {
		headings = found;
		root = el;
		const id = decodeURIComponent(route.url.hash.slice(1));
		const goal = `${path}#${id}`;
		if (id && jumped !== goal && found.some((h) => h.id === id)) {
			jumped = goal;
			stop?.();
			stop = stayAt(() => document.getElementById(id));
		}
		follow();
	}
	function jump(id: string) {
		document.getElementById(id)?.scrollIntoView({ behavior: 'smooth' });
		void goto(`${route.url.pathname}${route.url.search}#${id}`, {
			replace: true,
			reset: false
		});
	}
	function anchor(id: string, own: boolean) {
		jump(id);
		if (own) void copyLink(path, `#${id}`);
	}

	useShortcuts(() => ({
		id: 'view:wiki',
		title: () => t('wiki.title'),
		items: [
			{ keys: 'E', label: () => t('action.edit'), run: () => void goto(pageHref(path, 'edit')) },
			{
				keys: 'H',
				label: () => t('action.history'),
				run: () => void goto(pageHref(path, 'history'))
			}
		]
	}));

	/** On a phone the pencil floats at the thumb, wherever one is in the page. */
	const onPhone = inPhoneFrame();
	$effect(() =>
		frame.onFab({ label: t('action.edit'), icon: PencilLine, run: () => void editHere() })
	);
	/** To the editor, with the place one has on the screen. */
	function editHere() {
		const view = scroller();
		const top = (view?.getBoundingClientRect().top ?? 0) + 8;
		const blocks = [...(root?.querySelectorAll<HTMLElement>('.md > *') ?? [])];
		const seen = blocks.filter((el) => el.getBoundingClientRect().bottom > top && blockText(el));
		// Rather what begins on the screen than the end of a long table above it.
		const here = seen.find((el) => el.getBoundingClientRect().top > top - 24) ?? seen[0];
		wiki.readingAt = view && view.scrollTop > 0 && here ? blockText(here) : null;
		return goto(pageHref(path, 'edit'));
	}

	let folded = $state(true);
	$effect(() => {
		void path;
		folded = true;
	});
</script>

<div
	class="mx-auto flex w-full max-w-[78rem] items-start gap-10 px-4 {onPhone
		? 'pt-2 pb-24'
		: 'pt-5 pb-20'} sm:px-8 @min-[74rem]:pr-6 @min-[74rem]:pl-12"
>
	<article class="wiki-article min-w-0 flex-1">
		<header>
			<div class="flex min-h-9 items-start justify-between gap-3">
				<div class="min-w-0 self-center">
					<Breadcrumbs crumbs={page.breadcrumbs} oneLine={onPhone} />
				</div>
				<div class="wiki-chrome flex shrink-0 items-center gap-1">
					{#if !onPhone}
						<Button variant="primary" icon={PencilLine} href={pageHref(path, 'edit')}>
							{t('action.edit')}
						</Button>
					{/if}
					{#if page.body.trim()}
						<AskButton
							wiki
							size="md"
							label={assistantMessages('ask.wiki')}
							question={assistantMessages('ask.wikiPrompt')}
							compact={onPhone}
						/>
					{/if}
					<PageMenu {path} title={page.title} />
				</div>
			</div>
			<h1
				class="mt-3 text-[2rem] leading-tight font-bold tracking-[-0.022em] [overflow-wrap:anywhere] text-fg phone:text-[1.625rem]"
			>
				{page.title}
			</h1>
			<a
				href={pageHref(path, 'history')}
				class="mt-2.5 inline-flex max-w-full items-center gap-2 rounded-md text-[0.8125rem] text-subtle hover:text-muted touch:min-h-9"
				title="{t('action.history')} · {formatDateTime(page.updated_at)}"
			>
				{#if page.updated_by}
					<Avatar user={page.updated_by} size="xs" />
					<span class="truncate">
						{t('page.updated', { name: page.updated_by.name })} ·
						{formatRelative(page.updated_at)}
					</span>
				{:else}
					{t('page.updatedNobody')} {formatRelative(page.updated_at)}
				{/if}
			</a>
		</header>

		{#if draft}
			<div
				class="wiki-chrome mt-5 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg bg-accent-soft py-2 pr-2 pl-3.5 text-sm text-fg"
			>
				<p class="min-w-0 flex-1 basis-60">
					{t('draft.found', { when: formatRelative(new Date(draft.at)) })}
				</p>
				<div class="flex gap-1">
					<Button
						size="sm"
						variant="ghost"
						onclick={() => {
							dropDraft(path);
							draft = null;
						}}
					>
						{t('draft.discard')}
					</Button>
					<Button size="sm" href={pageHref(path, 'edit')}>{t('draft.continue')}</Button>
				</div>
			</div>
		{/if}

		{#if contents}
			<!-- Where there is no room for it on the right. -->
			<div class="wiki-chrome mt-6 rounded-lg border border-line bg-surface @min-[74rem]:hidden">
				<button
					type="button"
					class="flex h-10 w-full items-center gap-2 rounded-lg px-3.5 text-[0.8125rem] font-medium text-muted hover:text-fg touch:h-11"
					aria-expanded={!folded}
					onclick={() => (folded = !folded)}
				>
					<span class="flex-1 text-left">{t('page.contents')}</span>
					<ChevronDown
						size={15}
						class="transition-transform {folded ? '' : 'rotate-180'}"
						aria-hidden="true"
					/>
				</button>
				{#if !folded}
					<div class="px-3.5 pb-3.5">
						<Contents
							{headings}
							onpick={(id) => {
								folded = true;
								jump(id);
							}}
						/>
					</div>
				{/if}
			</div>
		{/if}

		{#if page.body.trim()}
			<!-- Another page starts anew; a new version of this one changes in place. -->
			{#key path}
				<Prose
					source={page.body}
					onchange={oncheck}
					anchors
					{onoutline}
					onanchor={anchor}
					class="mt-7"
				/>
			{/key}
		{:else if !children.length}
			<EmptyState title={t('page.empty')} class="mt-4">
				<Button icon={PencilLine} href={pageHref(path, 'edit')}>{t('page.emptyAction')}</Button>
			</EmptyState>
		{/if}

		{#if children.length}
			<section class="wiki-chrome mt-12" aria-labelledby="wiki-below">
				<h2 id="wiki-below" class="mb-2.5 text-[0.8125rem] font-semibold text-muted">
					{t('page.below', { title: page.title })}
				</h2>
				<ul class="grid gap-2 sm:grid-cols-2">
					{#each children as child (child.path)}
						<li>
							<a
								href={pageHref(child.path)}
								class="flex h-full items-center gap-3 rounded-xl border border-line bg-surface px-3.5 py-3 shadow-xs transition-[border-color,box-shadow] hover:border-line-strong hover:shadow-sm"
							>
								<FileText size={17} class="shrink-0 text-accent-text" aria-hidden="true" />
								<span class="min-w-0 flex-1">
									<span class="block truncate text-sm font-medium text-fg">{child.title}</span>
									{#if child.children.length}
										<span class="block text-xs text-subtle">
											{t('home.subpages', { count: child.children.length })}
										</span>
									{/if}
								</span>
							</a>
						</li>
					{/each}
				</ul>
				<Button
					variant="ghost"
					size="sm"
					icon={CornerDownRight}
					href={newPageHref(path)}
					class="mt-2"
				>
					{t('action.newChild')}
				</Button>
			</section>
		{/if}

		{#if page.backlinks.length}
			<section class="wiki-chrome mt-10 border-t border-line pt-5" aria-labelledby="wiki-back">
				<h2
					id="wiki-back"
					class="mb-1.5 flex items-center gap-1.5 text-[0.8125rem] font-semibold text-muted"
				>
					<Link2 size={14} aria-hidden="true" />{t('page.backlinks')}
				</h2>
				<ul class="flex flex-wrap gap-x-4 gap-y-1 text-sm">
					{#each page.backlinks as link (link.path)}
						<li>
							<a
								href={pageHref(link.path)}
								class="rounded-sm text-accent-text hover:underline touch:inline-block touch:py-2"
							>
								{link.title}
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	</article>

	<aside
		class="sticky top-8 hidden max-h-[calc(100dvh-7rem)] w-56 shrink-0 overflow-y-auto {contents
			? '@min-[74rem]:block'
			: ''}"
	>
		<h2 class="mb-2 text-[0.6875rem] font-semibold tracking-wider text-subtle uppercase">
			{t('page.contents')}
		</h2>
		<Contents {headings} {current} onpick={jump} />
	</aside>
</div>
