<script lang="ts">
	/** The task's files: pictures as thumbnails, everything else as a list. */
	import { FileText, Paperclip, RotateCcw, Trash2, X } from '@lucide/svelte';
	import type { Attachment, Task } from '$lib/api';
	import { Button, confirm, IconButton, Spinner } from '$lib/components/ui';
	import Lightbox from '$lib/features/markdown/Lightbox.svelte';
	import { formatBytes, formatDay, t as core } from '$lib/i18n/index.svelte';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import Section from './Section.svelte';
	import type { Upload, Uploads } from './uploads.svelte';

	let { task, uploads, onpick }: { task: Task; uploads: Uploads; onpick: () => void } = $props();
	const panel = usePanel();

	const images = $derived(task.attachments.filter((a) => a.is_image));
	const files = $derived(task.attachments.filter((a) => !a.is_image));
	let shown = $state<number | null>(null);
	let opener: HTMLElement | null = null;

	async function remove(a: Attachment) {
		const ok = await confirm({
			title: t('files.deleteTitle'),
			body: t(task.description.includes(a.url) ? 'files.deleteUsed' : 'files.deleteBody', {
				name: a.filename
			}),
			danger: true,
			confirmLabel: core('common.delete')
		});
		if (ok) void panel.detail.removeAttachment(a.id);
	}
	function retry(u: Upload) {
		uploads.dismiss(u);
		uploads.add([u.file], task.project_id, task.id);
	}
</script>

<Section id="files" title={t('files.title')} count={task.attachments.length}>
	{#snippet actions()}
		{#if panel.canEdit}
			<Button size="sm" variant="ghost" icon={Paperclip} onclick={onpick}>
				{t('files.upload')}
			</Button>
		{/if}
	{/snippet}
	{#if images.length}
		<ul class="grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-2">
			{#each images as a, i (a.id)}
				<li class="group/pic relative">
					<button
						type="button"
						class="block aspect-[4/3] w-full overflow-hidden rounded-lg border border-line bg-sunken"
						aria-label={t('files.open', { name: a.filename })}
						onclick={(e) => {
							opener = e.currentTarget;
							shown = i;
						}}
					>
						<img
							src={a.url}
							alt=""
							loading="lazy"
							decoding="async"
							class="size-full object-cover transition-transform duration-300 group-hover/pic:scale-[1.03]"
						/>
					</button>
					{#if panel.canEdit}
						<IconButton
							icon={Trash2}
							size="sm"
							label={t('files.delete', { name: a.filename })}
							class="absolute! top-1 right-1 bg-black/55! text-white! opacity-0 group-hover/pic:opacity-100 hover:bg-black/75! focus-visible:opacity-100 touch:size-9 touch:opacity-100"
							onclick={() => void remove(a)}
						/>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
	{#if files.length || uploads.list.length}
		<ul
			class="divide-y divide-line overflow-hidden rounded-lg border border-line {images.length
				? 'mt-2'
				: ''}"
		>
			{#each files as a (a.id)}
				<li
					class="group/file relative flex min-h-10 items-center gap-2.5 px-3 hover:bg-hover touch:min-h-12"
				>
					<FileText size={16} class="shrink-0 text-muted" aria-hidden="true" />
					<a
						href={a.url}
						download={a.filename}
						class="min-w-0 flex-1 truncate py-2 text-sm text-fg hover:underline"
					>
						{a.filename}
					</a>
					<span class="shrink-0 text-xs text-subtle tabular">
						{formatBytes(a.size)} · {formatDay(a.created_at)}
					</span>
					{#if panel.canEdit}
						<IconButton
							icon={Trash2}
							size="sm"
							label={t('files.delete', { name: a.filename })}
							class="absolute! right-2 bg-raised opacity-0 shadow-xs group-hover/file:opacity-100 focus-visible:opacity-100 touch:relative! touch:right-0 touch:-mr-2 touch:bg-transparent touch:opacity-100 touch:shadow-none"
							onclick={() => void remove(a)}
						/>
					{/if}
				</li>
			{/each}
			{#each uploads.list as u (u.key)}
				<li
					class="flex min-h-10 items-center gap-2.5 px-3 py-1.5 text-sm touch:min-h-12"
					role={u.error ? 'alert' : 'status'}
				>
					{#if u.error}
						<FileText size={16} class="shrink-0 text-danger-text" aria-hidden="true" />
						<span class="min-w-0 flex-1">
							<span class="block truncate">{u.file.name}</span>
							<span class="block text-[0.8125rem] text-danger-text">{u.error}</span>
						</span>
						<IconButton
							icon={RotateCcw}
							size="sm"
							label={core('common.retry')}
							onclick={() => retry(u)}
						/>
						<IconButton
							icon={X}
							size="sm"
							label={core('common.dismiss')}
							onclick={() => uploads.dismiss(u)}
						/>
					{:else}
						<Spinner size={16} label={null} />
						<span class="min-w-0 flex-1 truncate text-muted">
							{t('files.uploading', { name: u.file.name })}
						</span>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</Section>

<Lightbox
	images={images.map((a) => ({ src: a.url, alt: a.filename }))}
	bind:index={shown}
	onclose={() => opener?.focus()}
/>
