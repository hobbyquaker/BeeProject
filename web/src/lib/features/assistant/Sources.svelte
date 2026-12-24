<script lang="ts">
	/** The web pages an answer rests on. Links only: nothing of them is fetched by the browser. */
	import { ExternalLink } from '@lucide/svelte';
	import type { Source } from '$lib/api';
	import { host } from './logic';
	import { t } from './messages';

	let { sources }: { sources: Source[] } = $props();

	const FEW = 4;
	let all = $state(false);
	/** Only what a browser opens as a page. */
	const links = $derived(sources.filter((s) => /^https?:\/\//i.test(s.url)));
	const shown = $derived(all || links.length <= FEW + 1 ? links : links.slice(0, FEW));
</script>

{#if links.length}
	<section class="rounded-lg bg-sunken px-3 py-2" aria-label={t('sources.title')}>
		<h3 class="text-xs font-medium text-muted">{t('sources.title')}</h3>
		<ul class="mt-0.5 flex flex-col">
			{#each shown as s (s.url)}
				<li class="min-w-0">
					<a
						href={s.url}
						target="_blank"
						rel="noopener noreferrer nofollow"
						referrerpolicy="no-referrer"
						title={s.url}
						class="group flex h-6 items-center gap-1.5 rounded-sm text-[0.8125rem] touch:h-10"
					>
						<span class="truncate text-accent-text group-hover:underline">
							{s.title || host(s.url)}
						</span>
						{#if s.title}<span class="shrink-0 text-xs text-subtle">{host(s.url)}</span>{/if}
						<ExternalLink size={11} class="shrink-0 text-subtle" aria-label={t('sources.newTab')} />
					</a>
				</li>
			{/each}
		</ul>
		{#if shown.length < links.length}
			<button
				type="button"
				class="text-xs text-muted hover:text-fg hover:underline touch:min-h-9"
				onclick={() => (all = true)}
			>
				{t('sources.more', { count: links.length - shown.length })}
			</button>
		{/if}
	</section>
{/if}
