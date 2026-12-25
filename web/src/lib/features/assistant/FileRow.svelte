<script lang="ts">
	/** What goes with the next message, above the input: pictures small, files by name, each removable. */
	import { FileText, X } from '@lucide/svelte';
	import { Spinner } from '$lib/components/ui';
	import { formatBytes } from '$lib/i18n/index.svelte';
	import { files, type Attached } from './files.svelte';
	import { t } from './messages';

	const good = $derived(files.list.filter((a) => !a.error));
	const bad = $derived(files.list.filter((a) => a.error));
</script>

{#snippet remove(a: Attached, cls: string)}
	<button
		type="button"
		class="inline-flex shrink-0 items-center justify-center rounded-full {cls}"
		aria-label={t('file.remove', { name: a.file.name })}
		title={t('file.remove', { name: a.file.name })}
		onclick={() => files.remove(a.key)}
	>
		<X size={14} strokeWidth={2.4} aria-hidden="true" />
	</button>
{/snippet}

{#snippet progress(a: Attached)}
	{#if !a.done}
		<span
			role="progressbar"
			aria-label={t('file.uploading', { name: a.file.name })}
			aria-valuemin={0}
			aria-valuemax={100}
			aria-valuenow={Math.round(a.progress * 100)}
			class="absolute inset-x-0 bottom-0 h-1 bg-line-strong"
		>
			<span class="block h-full bg-accent transition-[width]" style:width="{a.progress * 100}%"
			></span>
		</span>
	{/if}
{/snippet}

{#if bad.length}
	<ul class="mb-1.5 flex max-h-32 flex-col gap-1 overflow-y-auto lying:max-h-16">
		{#each bad as a (a.key)}
			<li
				role="alert"
				class="flex items-start gap-2 rounded-lg bg-danger-soft py-1.5 pr-1 pl-3 text-[0.8125rem] leading-5 text-danger-text"
			>
				<span class="min-w-0 flex-1 [overflow-wrap:anywhere]">
					<span class="font-medium">{a.file.name}:</span>
					{a.error}
				</span>
				{@render remove(a, 'size-6 hover:bg-hover touch:-my-1.5 touch:size-9')}
			</li>
		{/each}
	</ul>
{/if}
{#if good.length}
	<ul
		class="mb-1.5 flex gap-2 overflow-x-auto overscroll-x-contain"
		aria-label={t('file.attached')}
	>
		{#each good as a (a.key)}
			{#if a.preview}
				<li
					class="relative size-16 shrink-0 overflow-hidden rounded-lg border border-line bg-sunken lying:size-12"
				>
					<img src={a.preview} alt={a.file.name} class="size-full object-cover" />
					{#if !a.done}
						<span class="absolute inset-0 flex items-center justify-center bg-surface/60">
							<Spinner size={18} label={null} />
						</span>
					{/if}
					{@render progress(a)}
					<!-- A finger gets the whole corner, not just the cross. -->
					{@render remove(
						a,
						'absolute top-0.5 right-0.5 size-6 bg-black/60 text-white after:absolute after:-inset-1 hover:bg-black/80 touch:after:-bottom-2.5 touch:after:-left-2.5'
					)}
				</li>
			{:else}
				<li
					class="relative flex h-16 w-52 shrink-0 items-center gap-2 overflow-hidden rounded-lg border border-line bg-sunken pr-1 pl-2.5 lying:h-12"
				>
					{#if a.done}
						<FileText size={18} class="shrink-0 text-muted" aria-hidden="true" />
					{:else}
						<Spinner size={18} label={null} />
					{/if}
					<span class="min-w-0 flex-1 leading-tight">
						<span class="block truncate text-[0.8125rem] font-medium text-fg" title={a.file.name}>
							{a.file.name}
						</span>
						<span class="text-xs text-subtle tabular">{formatBytes(a.file.size)}</span>
					</span>
					{@render remove(a, 'size-7 text-muted hover:bg-hover hover:text-fg touch:size-10')}
					{@render progress(a)}
				</li>
			{/if}
		{/each}
	</ul>
{/if}
