<script lang="ts">
	/** The start of the wiki: search, the pages at the top and what is new; ideas when it is empty. */
	import { ArrowRight, FileText, Plus } from '@lucide/svelte';
	import { Button, Skeleton } from '$lib/components/ui';
	import { goto } from '$app/navigation';
	import { frame, inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import Changes from './Changes.svelte';
	import { ideaHref, ideas } from './ideas';
	import { t } from './messages';
	import SearchField from './SearchField.svelte';
	import { newPageHref, pageHref } from './text';
	import { countBelow } from './tree';
	import { wiki } from './wiki.svelte';

	/** The header says "Wiki" there, and the floating button writes a new page. */
	const onPhone = inPhoneFrame();
	$effect(() => frame.onFab({ label: t('action.new'), run: () => void goto(newPageHref()) }));

	/** Nothing yet, or only the page the server welcomes people with. */
	const empty = $derived(wiki.loaded && wiki.index.size <= 1);
</script>

<svelte:head><title>Wiki · BeeProject</title></svelte:head>

<div
	class="mx-auto flex w-full max-w-[62rem] flex-col px-4 pt-8 pb-16 sm:px-8 {onPhone
		? '!pt-4 !pb-24'
		: ''}"
>
	{#if !wiki.loaded}
		<div class="flex flex-col gap-4" aria-busy="true">
			<Skeleton class="h-8 w-32" />
			<Skeleton class="h-11 w-full rounded-xl" />
			<div class="mt-4 grid gap-3 sm:grid-cols-2">
				{#each [0, 1, 2, 3] as i (i)}<Skeleton class="h-28 rounded-xl" />{/each}
			</div>
		</div>
	{:else if empty}
		<div class="mx-auto flex max-w-xl flex-col items-center pt-4 text-center">
			<img src="/brand/logo.svg" alt="" class="size-24 drop-shadow-sm select-none" />
			<h1 class="mt-4 text-2xl font-bold tracking-tight text-fg">{t('home.emptyTitle')}</h1>
			<p class="mt-2.5 text-[0.9375rem] leading-relaxed text-pretty text-muted">
				{t('home.emptyHint')}
			</p>
		</div>
		<h2 class="sr-only">{t('home.ideas')}</h2>
		<ul class="mx-auto mt-8 grid w-full max-w-2xl gap-3 sm:grid-cols-2">
			{#each ideas as idea (idea.id)}
				<li>
					<a
						href={ideaHref(idea.id)}
						class="group flex h-full items-start gap-3.5 rounded-xl border border-line bg-surface p-4 shadow-xs transition-[border-color,box-shadow] hover:border-line-strong hover:shadow-md"
					>
						<span
							class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent-text"
						>
							<idea.icon size={20} strokeWidth={1.8} aria-hidden="true" />
						</span>
						<span class="min-w-0 flex-1">
							<span class="block font-semibold text-fg">{t(`idea.${idea.id}`)}</span>
							<span class="mt-0.5 block text-[0.8125rem] leading-snug text-muted">
								{t(`idea.${idea.id}Hint`)}
							</span>
						</span>
						<Plus size={16} class="shrink-0 text-subtle group-hover:text-fg" aria-hidden="true" />
					</a>
				</li>
			{/each}
		</ul>
		<div class="mt-6 flex flex-wrap items-center justify-center gap-2">
			<Button variant="primary" icon={Plus} href={newPageHref()}>{t('action.new')}</Button>
			{#each wiki.tree as node (node.path)}
				<Button variant="ghost" icon={FileText} href={pageHref(node.path)}>{node.title}</Button>
			{/each}
		</div>
	{:else}
		{#if onPhone}
			<h1 class="sr-only">{t('wiki.title')}</h1>
		{:else}
			<div class="flex items-start justify-between gap-4">
				<div>
					<h1 class="text-2xl font-bold tracking-tight text-fg">{t('wiki.title')}</h1>
					<p class="mt-0.5 text-sm text-muted">{t('wiki.intro')}</p>
				</div>
				<Button variant="primary" icon={Plus} href={newPageHref()}>{t('action.new')}</Button>
			</div>
		{/if}
		<SearchField size="lg" class="{onPhone ? '' : 'mt-5'} @min-[56rem]:hidden" />

		<h2 class="sr-only">{t('nav.pages')}</h2>
		<ul
			class="{onPhone
				? 'mt-4'
				: 'mt-7'} grid gap-3 @min-[40rem]:grid-cols-2 @min-[80rem]:grid-cols-3"
		>
			{#each wiki.tree as node (node.path)}
				<li
					class="group relative flex flex-col rounded-xl border border-line bg-surface p-4 shadow-xs transition-[border-color,box-shadow] hover:border-line-strong hover:shadow-md"
				>
					<h3 class="font-semibold [overflow-wrap:anywhere] text-fg">
						<!-- The whole card is the link; the pages below are links of their own above it. -->
						<a href={pageHref(node.path)} class="after:absolute after:inset-0 after:rounded-xl">
							{node.title}
						</a>
					</h3>
					{#if node.children.length}
						<ul class="mt-1.5 flex flex-wrap gap-x-3 gap-y-0.5 text-[0.8125rem]">
							{#each node.children.slice(0, 5) as child (child.path)}
								<li>
									<a
										href={pageHref(child.path)}
										class="relative rounded-sm text-muted hover:text-fg hover:underline touch:inline-block touch:py-1.5"
									>
										{child.title}
									</a>
								</li>
							{/each}
							{#if countBelow(node) > Math.min(5, node.children.length)}
								<li class="text-subtle">
									+{countBelow(node) - Math.min(5, node.children.length)}
								</li>
							{/if}
						</ul>
					{:else}
						<p class="mt-1.5 text-[0.8125rem] text-subtle">{t('home.subpages', { count: 0 })}</p>
					{/if}
				</li>
			{/each}
		</ul>

		<section class="mt-10" aria-labelledby="wiki-news">
			<div class="mb-1.5 flex items-center justify-between px-3">
				<h2 id="wiki-news" class="text-[0.8125rem] font-semibold text-muted">
					{t('home.changes')}
				</h2>
				<Button size="sm" variant="ghost" iconRight={ArrowRight} href="/wiki/_recent">
					{t('recent.all')}
				</Button>
			</div>
			<Changes limit={6} />
		</section>
	{/if}
</div>
