<script lang="ts">
	/**
	 * The illustrated guide in the language of the interface. Text and pictures come from the server
	 * when the page is opened (they are in the binary, not in the bundle). Works without being signed in.
	 */
	import { ArrowLeft } from '@lucide/svelte';
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { Button, IconButton, Skeleton } from '$lib/components/ui';
	import { guideFile, readGuide } from '$lib/features/help/guide';
	import { t } from '$lib/features/help/messages';
	import { Markdown } from '$lib/features/markdown';
	import { i18n, t as core } from '$lib/i18n/index.svelte';

	const topic = $derived(page.params.page);
	const file = $derived(guideFile(i18n.locale, topic));

	let content = $state.raw<ReturnType<typeof readGuide>>(null);
	let problem = $state<'missing' | 'error' | null>(null);

	/** Where the reader came from, however many pages of the guide lie between. */
	let outside = $state('/');
	afterNavigate(({ from }) => {
		if (from?.url && !/^\/help(\/|$)/.test(from.url.pathname))
			outside = from.url.pathname + from.url.search;
	});

	async function load(from: string | null) {
		problem = null;
		content = null;
		let next: ReturnType<typeof readGuide> = null;
		let missing = !from;
		if (from) {
			try {
				const answer = await fetch(from);
				missing = answer.status === 404;
				if (answer.ok) next = readGuide(await answer.text(), i18n.locale);
			} catch {
				// Said below.
			}
		}
		if (from !== file) return; // the reader is on another page by now
		content = next;
		if (!next) problem = missing ? 'missing' : 'error';
	}
	$effect(() => void load(file));
</script>

<svelte:head>
	<title>{content?.title ?? t('title')} · {t('title')} · BeeProject</title>
</svelte:head>

<main class="mx-auto flex min-h-dvh w-full max-w-2xl flex-col px-4 pt-safe pb-safe sm:px-6">
	<header class="flex items-center gap-2 pt-5">
		<IconButton
			icon={ArrowLeft}
			label={core('common.back')}
			href={topic ? '/help' : outside}
			class="-ml-2"
		/>
		<p class="text-sm font-medium text-muted">{t('title')}</p>
	</header>
	{#if content}
		<h1 class="mt-2 mb-4 text-3xl font-extrabold tracking-tight text-balance text-fg">
			{content.title}
		</h1>
		<Markdown source={content.body} projectKeys={[]} people={[]} class="guide pb-12" />
	{:else if problem}
		<p class="mt-4 flex flex-wrap items-center gap-3 text-sm text-muted" role="alert">
			{t(problem)}
			{#if problem === 'missing'}
				<Button size="sm" href="/help">{t('start')}</Button>
			{:else}
				<Button size="sm" onclick={() => load(file)}>{core('common.retry')}</Button>
			{/if}
		</p>
	{:else}
		<Skeleton class="mt-4 h-96 w-full rounded-xl" />
	{/if}
</main>

<style>
	/* The pictures carry it: as wide as the text, larger than in a description. */
	main :global(.guide) {
		font-size: 1.0625rem;
		line-height: 1.55;
	}
	main :global(.guide .md-image) {
		display: block;
		width: 100%;
	}
	main :global(.guide .md-image img) {
		width: 100%;
		max-height: none;
		min-height: 12rem;
	}
	/* Several in a row are the upright stories: side by side, on a phone to swipe through. */
	main :global(.guide .md-gallery) {
		display: flex;
		gap: 0.75rem;
		overflow-x: auto;
		scroll-snap-type: x mandatory;
		padding-bottom: 0.5rem;
	}
	main :global(.guide .md-gallery .md-image) {
		flex: 1 0 min(17rem, 78%);
		aspect-ratio: 720 / 1280;
		scroll-snap-align: center;
	}
	@media (min-width: 640px) {
		main :global(.guide .md-gallery .md-image) {
			flex-basis: 0;
		}
	}
</style>
