<script lang="ts">
	/** `/wiki/_search?q=`: what was found, with the place in the text. */
	import { FilePlus2 } from '@lucide/svelte';
	import { page as route } from '$app/state';
	import { api, type WikiHit } from '$lib/api';
	import { Button, EmptyState, ErrorState } from '$lib/components/ui';
	import { t } from './messages';
	import SearchField from './SearchField.svelte';
	import { newPageHref, pageHref, pathText, snippetParts, titleParts } from './text';
	import { ancestors } from './tree';
	import { wiki } from './wiki.svelte';

	const query = $derived((route.url.searchParams.get('q') ?? '').trim());
	let found = $state.raw<{ query: string; hits: WikiHit[] } | null>(null);
	let error = $state.raw<unknown>(null);

	$effect(() => {
		const q = query;
		if (!q) {
			found = null;
			return;
		}
		const ctl = new AbortController();
		api.wiki.search(q, { limit: 50, signal: ctl.signal }).then(
			(hits) => {
				if (ctl.signal.aborted) return;
				found = { query: q, hits };
				error = null;
			},
			(e) => {
				if (!ctl.signal.aborted) error = e;
			}
		);
		return () => ctl.abort();
	});

	const above = (path: string) =>
		pathText(
			ancestors(path)
				.map((p) => wiki.index.get(p)?.node)
				.filter((n) => n !== undefined)
		);

	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
		const all = [...document.querySelectorAll<HTMLElement>('[data-hit]')];
		const at = all.indexOf(document.activeElement as HTMLElement);
		if (at < 0) return;
		e.preventDefault();
		const next = all[at + (e.key === 'ArrowDown' ? 1 : -1)];
		if (next) next.focus();
		else if (e.key === 'ArrowUp')
			[...document.querySelectorAll<HTMLElement>('search input')]
				.find((i) => i.offsetParent)
				?.focus();
	}
</script>

<svelte:head>
	<title>{query ? `${query} · ` : ''}{t('search.title')} · Wiki · BeeProject</title>
</svelte:head>

{#snippet marked(parts: { text: string; hit: boolean }[])}
	{#each parts as p, i (i)}{#if p.hit}<mark class="rounded-xs bg-accent/35 text-inherit">
				{p.text}
			</mark>{:else}{p.text}{/if}{/each}
{/snippet}

<div class="mx-auto flex w-full max-w-[46rem] flex-col px-4 pt-6 pb-16 sm:px-8">
	<h1 class="sr-only">{t('search.title')}</h1>
	<SearchField size="lg" autofocus={!query} class="mb-5 @min-[56rem]:hidden" />
	{#if error}
		<ErrorState {error} />
	{:else if !query}
		<EmptyState title={t('search.start')} description={t('search.startHint')} />
	{:else if found && !found.hits.length}
		<EmptyState title={t('search.none', { q: found.query })} description={t('search.noneHint')}>
			<Button icon={FilePlus2} href={newPageHref('', found.query)}>
				{t('search.create', { q: found.query })}
			</Button>
		</EmptyState>
	{:else if found}
		<p class="px-3.5 pb-1 text-xs text-subtle" role="status">
			{t('search.count', { count: found.hits.length })}
		</p>
		<ul class="flex flex-col">
			{#each found.hits as hit (hit.path)}
				{const place = $derived(above(hit.path))}
				<li>
					<a
						data-hit
						href={pageHref(hit.path)}
						class="block rounded-xl px-3.5 py-3 transition-colors hover:bg-hover"
						{onkeydown}
					>
						{#if place}<span class="block truncate text-xs text-subtle">{place}</span>{/if}
						<span class="block font-semibold [overflow-wrap:anywhere] text-fg">
							{@render marked(titleParts(hit.title, found.query))}
						</span>
						{#if hit.snippet.trim()}
							<span
								class="mt-0.5 line-clamp-2 text-sm leading-relaxed [overflow-wrap:anywhere] text-muted"
							>
								{@render marked(snippetParts(hit.snippet))}
							</span>
						{/if}
					</a>
				</li>
			{/each}
		</ul>
	{/if}
</div>
