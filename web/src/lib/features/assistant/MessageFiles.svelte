<script lang="ts">
	/** What was sent along with a question: pictures to enlarge, files to download. */
	import { FileText } from '@lucide/svelte';
	import type { AssistantFile } from '$lib/api';
	import Lightbox from '$lib/features/markdown/Lightbox.svelte';
	import { formatBytes } from '$lib/i18n/index.svelte';
	import { t } from './messages';

	let { files }: { files: AssistantFile[] } = $props();
	const pictures = $derived(files.filter((f) => f.view_url));
	const others = $derived(files.filter((f) => !f.view_url));
	let shown = $state<number | null>(null);
	let opener: HTMLElement | null = null;
</script>

{#if pictures.length}
	<ul class="flex flex-wrap justify-end gap-1.5">
		{#each pictures as f, i (f.id)}
			<li>
				<button
					type="button"
					class="block overflow-hidden rounded-xl border border-line bg-sunken"
					aria-label={t('file.open', { name: f.filename })}
					onclick={(e) => {
						opener = e.currentTarget;
						shown = i;
					}}
				>
					<!-- Its size is known before it is there, so nothing moves. -->
					<img
						src={f.view_url}
						alt=""
						width={f.width}
						height={f.height}
						decoding="async"
						class="object-cover {pictures.length > 1
							? 'size-24'
							: 'h-auto max-h-56 w-auto max-w-full min-w-16'}"
					/>
				</button>
			</li>
		{/each}
	</ul>
{/if}
{#if others.length}
	<ul class="flex max-w-full flex-col gap-1.5">
		{#each others as f (f.id)}
			<li>
				<a
					href={f.url}
					download={f.filename}
					class="flex min-h-11 items-center gap-2.5 rounded-xl border border-line bg-surface px-3 py-1.5 hover:bg-hover"
				>
					<FileText size={18} class="shrink-0 text-muted" aria-hidden="true" />
					<span class="min-w-0 leading-tight">
						<span class="block truncate text-[0.8125rem] font-medium text-fg">{f.filename}</span>
						<span class="text-xs text-subtle tabular">
							{formatBytes(f.size)}{f.pages ? ` · ${t('file.pages', { count: f.pages })}` : ''}
						</span>
					</span>
				</a>
			</li>
		{/each}
	</ul>
{/if}

<Lightbox
	images={pictures.map((f) => ({ src: f.view_url!, alt: f.filename }))}
	bind:index={shown}
	onclose={() => opener?.focus()}
/>
