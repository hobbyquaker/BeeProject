<script lang="ts">
	/**
	 * The licence of BeeProject and those of everything that is built in. The text comes from the
	 * server when the page is opened; it is not part of the bundle. Works without being signed in.
	 */
	import { ArrowLeft, ChevronRight, FileText } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { afterNavigate } from '$app/navigation';
	import { Badge, Button, IconButton, Skeleton } from '$lib/components/ui';
	import { t } from '$lib/features/licenses/messages';
	import { parseLicenses, type LicenseEntry } from '$lib/features/licenses/parse';
	import { t as core } from '$lib/i18n/index.svelte';

	const DOCUMENT = '/licenses.txt';
	let entries = $state.raw<LicenseEntry[] | null>(null);
	let failed = $state(false);

	/** Where one came from: an installed app on the phone has no back button of its own. */
	let back = $state('/');
	afterNavigate(({ from }) => {
		if (from?.url) back = from.url.pathname + from.url.search;
	});

	async function load() {
		failed = false;
		try {
			const answer = await fetch(DOCUMENT);
			entries = answer.ok ? parseLicenses(await answer.text()) : null;
		} catch {
			entries = null;
		}
		failed = !entries;
	}
	onMount(load);
</script>

<svelte:head><title>{t('title')} · BeeProject</title></svelte:head>

<main class="mx-auto flex min-h-dvh w-full max-w-3xl flex-col px-4 pt-safe pb-safe sm:px-6">
	<header class="flex items-center gap-2 pt-5">
		<IconButton icon={ArrowLeft} label={core('common.back')} href={back} class="-ml-2" />
		<h1 class="text-xl leading-7 font-semibold tracking-tight text-fg">{t('title')}</h1>
	</header>
	<p class="mt-3 max-w-prose text-sm text-pretty text-muted">{t('intro')}</p>
	<div class="mt-2 mb-4 -ml-2.5">
		<Button size="sm" variant="ghost" icon={FileText} href={DOCUMENT} data-sveltekit-reload>
			{t('plain')}
		</Button>
	</div>

	{#if failed}
		<p class="flex flex-wrap items-center gap-3 text-sm text-muted" role="alert">
			{t('error')}
			<Button size="sm" onclick={load}>{core('common.retry')}</Button>
		</p>
	{:else if !entries}
		<Skeleton class="h-96 w-full rounded-xl" />
	{:else}
		<ul class="mb-10 divide-y divide-line overflow-hidden rounded-xl border border-line bg-surface">
			{#each entries as entry, i (i)}
				<li>
					<details class="group">
						<summary
							class="flex cursor-pointer list-none items-start gap-2.5 px-3.5 py-3 hover:bg-hover focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring [&::-webkit-details-marker]:hidden"
						>
							<ChevronRight
								size={16}
								class="mt-0.5 shrink-0 text-subtle transition-transform group-open:rotate-90"
								aria-hidden="true"
							/>
							<span class="min-w-0 flex-1 text-sm leading-5 [overflow-wrap:anywhere] text-fg">
								{#each entry.parts as part (part.name)}
									<span class="block">{part.name}</span>
								{/each}
							</span>
							<Badge size="sm">{entry.license}</Badge>
						</summary>
						<div class="border-t border-line px-3.5 py-3">
							{#each entry.parts.filter((p) => p.source) as part (part.name)}
								<a
									href={part.source}
									target="_blank"
									rel="noopener noreferrer"
									class="block py-0.5 text-[0.8125rem] [overflow-wrap:anywhere] text-accent-text hover:underline"
								>
									{part.source}
								</a>
							{/each}
							<pre
								class="mt-2 font-mono text-xs leading-5 [overflow-wrap:anywhere] whitespace-pre-wrap text-muted">{entry.text}</pre>
						</div>
					</details>
				</li>
			{/each}
		</ul>
	{/if}
</main>
