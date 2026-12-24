<script lang="ts">
	/**
	 * `/wiki/_print?path=&subtree=1`: a page, or a page with everything below it, as it will be on
	 * paper. "Save as PDF" is the browser's print dialog. Lies over the whole application in the
	 * document's body, so that the print has nothing else in it.
	 */
	import { ArrowLeft, Printer } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { page as route } from '$app/state';
	import { api, type WikiPage } from '$lib/api';
	import { Button, Checkbox, EmptyState, Spinner } from '$lib/components/ui';
	import { formatDate } from '$lib/i18n/index.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';
	import { fitTables } from './paper';
	import Prose from './Prose.svelte';
	import { pageHref, pathText, printHref } from './text';

	const path = $derived(route.url.searchParams.get('path') ?? '');
	const subtree = $derived(route.url.searchParams.has('subtree') || !path);
	let contents = $state(true);
	let pages = $state.raw<WikiPage[] | null>(null);
	let error = $state.raw<unknown>(null);
	let ready = $state(false);
	let paper = $state<HTMLElement>();
	let hasBelow = $state(false);

	$effect(() => {
		const opts = { path, subtree };
		const ctl = new AbortController();
		ready = false;
		api.wiki.export({ ...opts, signal: ctl.signal }).then(
			(got) => {
				if (ctl.signal.aborted) return;
				pages = got;
				error = null;
			},
			(e) => {
				if (!ctl.signal.aborted) error = e;
			}
		);
		if (!opts.subtree)
			api.wiki.tree({ signal: ctl.signal }).then(
				(tree) => {
					const find = (nodes: typeof tree): boolean =>
						nodes.some((n) => (n.path === path ? n.children.length > 0 : find(n.children)));
					hasBelow = find(tree);
				},
				() => {}
			);
		else hasBelow = !!path;
		return () => ctl.abort();
	});

	// The text is put into the page by script, and once more when the names and projects it refers to
	// have arrived: what it needs for paper is done to each version of it.
	$effect(() => {
		const el = paper;
		const got = pages;
		if (!el || !got) return;
		let run = 0;
		const go = async () => {
			const mine = ++run;
			ready = false;
			await tick();
			await document.fonts?.ready;
			if (mine !== run) return;
			await prepare(got);
			if (mine === run) ready = true;
		};
		void go();
		const watch = new MutationObserver(() => void go());
		watch.observe(el, { childList: true, subtree: true });
		return () => {
			run = -1;
			watch.disconnect();
		};
	});

	const idOf = (p: string) => `page-${p.replaceAll('/', '--')}`;

	/** Lazy pictures would be missing on paper, and links lead to places on paper where they can. */
	async function prepare(got: readonly WikiPage[]) {
		if (!paper) return;
		const here = new Set(got.map((p) => p.path));
		for (const a of paper.querySelectorAll<HTMLAnchorElement>('.md a[href]')) {
			const url = new URL(a.href, location.href);
			const target = decodeURIComponent(url.pathname).replace(/^\/wiki\//, '');
			if (url.origin === location.origin) {
				if (here.has(target)) a.setAttribute('href', `#${idOf(target)}`);
			} else if (
				/^https?:$/.test(url.protocol) &&
				!a.textContent?.includes(url.host) &&
				!a.querySelector('img')
			) {
				a.dataset.printUrl = url.href.replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '');
			}
		}
		fitTables(paper, t('print.landscape'));
		const images = [...paper.querySelectorAll('img')];
		for (const img of images) img.loading = 'eager';
		await Promise.race([
			Promise.all(images.map((img) => img.decode().catch(() => {}))),
			new Promise((done) => setTimeout(done, 15_000))
		]);
	}

	/** In the body, beside the application instead of in it. */
	function outside(el: HTMLElement) {
		document.body.append(el);
		return () => el.remove();
	}

	const name = $derived(
		path ? (pages?.find((p) => p.path === path)?.title ?? pages?.[0]?.title ?? '') : t('print.wiki')
	);
	/** How deep a page is below the first one. */
	const depth = (p: WikiPage) =>
		p.path.split('/').length - (path ? (pages?.[0]?.path.split('/').length ?? 1) : 1);
	const back = () => goto(path ? pageHref(path) : '/wiki');
</script>

<svelte:head><title>{name || t('print.title')}</title></svelte:head>
<svelte:window
	onkeydown={(e) => {
		if (e.key === 'Escape' && !e.defaultPrevented) void back();
	}}
/>

<div
	class="wiki-paper-host fixed inset-0 z-[45] overflow-y-auto bg-sunken text-fg"
	data-theme="light"
	{@attach outside}
>
	<div
		class="wiki-paper-tools sticky top-0 z-10 border-b border-line bg-canvas/95 pt-safe backdrop-blur-md"
	>
		<div class="mx-auto flex max-w-[60rem] flex-wrap items-center gap-x-5 gap-y-2 px-4 py-3">
			<Button variant="ghost" icon={ArrowLeft} onclick={back} class="-ml-2">
				{t('print.back')}
			</Button>
			<div class="flex flex-1 flex-wrap items-center gap-x-5 gap-y-2">
				{#if hasBelow}
					<Checkbox
						label={t('print.below')}
						checked={subtree}
						onchange={(on: boolean) => goto(printHref(path, on), { replace: true })}
					/>
				{/if}
				{#if (pages?.length ?? 0) > 1}
					<Checkbox label={t('print.contents')} bind:checked={contents} />
				{/if}
			</div>
			<Button
				variant="primary"
				icon={Printer}
				loading={!ready && !error}
				onclick={() => window.print()}
			>
				{t('print.go')}
			</Button>
			<p class="w-full text-xs text-subtle" role="status">
				{ready ? t('print.hint') : t('print.loading')}
			</p>
		</div>
	</div>

	{#if error}
		<EmptyState title={errorMessage(error)}>
			<Button onclick={back}>{t('print.back')}</Button>
		</EmptyState>
	{:else if !pages}
		<div class="flex justify-center py-20"><Spinner size={22} /></div>
	{:else}
		<div
			bind:this={paper}
			class="wiki-paper mx-auto my-8 max-w-[210mm] bg-surface px-[18mm] py-[16mm] shadow-md max-sm:my-0 max-sm:px-5 max-sm:py-6"
		>
			{#if pages.length > 1 && contents}
				<section class="wiki-sheet mb-16 border-b border-dashed border-line pb-16">
					<p class="text-[10pt] text-muted">
						{t('print.asOf', { date: formatDate(new Date(), 'medium') })}
					</p>
					<h1 class="mt-1 text-[24pt] leading-tight font-bold tracking-tight">{name}</h1>
					<h2 class="mt-8 mb-2 text-[12pt] font-semibold">{t('print.contentsTitle')}</h2>
					<ul class="text-[11pt] leading-relaxed">
						{#each pages as p (p.path)}
							<li style="padding-left: {depth(p) * 1.25}rem">
								<a href="#{idOf(p.path)}" class={depth(p) ? '' : 'font-medium'}>{p.title}</a>
							</li>
						{/each}
					</ul>
				</section>
			{/if}
			{#each pages as p, i (p.path)}
				<section
					id={idOf(p.path)}
					class="wiki-sheet {i < pages.length - 1
						? 'mb-16 border-b border-dashed border-line pb-16'
						: ''}"
				>
					{#if p.breadcrumbs.length}
						<p class="text-[9.5pt] text-muted">{pathText(p.breadcrumbs)}</p>
					{/if}
					<h1
						class="mb-6 text-[22pt] leading-tight font-bold tracking-tight [overflow-wrap:anywhere]"
					>
						{p.title}
					</h1>
					<Prose source={p.body} prefix="{idOf(p.path)}-" />
				</section>
			{/each}
		</div>
	{/if}
</div>
