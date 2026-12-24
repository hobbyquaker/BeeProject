<script lang="ts">
	/** Whether the copy of the wiki on another server is current. Nothing without such a copy. */
	import { CloudAlert, CloudCheck, CloudUpload } from '@lucide/svelte';
	import { api, type WikiMirror } from '$lib/api';
	import { Popover } from '$lib/components/ui';
	import { formatRelative } from '$lib/i18n/index.svelte';
	import { onLive } from '$lib/stores/live.svelte';
	import { t } from './messages';

	let mirror = $state.raw<WikiMirror | null>(null);
	let timer: ReturnType<typeof setTimeout> | undefined;

	async function load() {
		clearTimeout(timer);
		try {
			mirror = await api.wiki.mirror();
		} catch {
			return; // not worth a message
		}
		if (mirror.enabled) timer = setTimeout(load, mirror.pending ? 8000 : 60_000);
	}
	$effect(() => {
		void load();
		return () => clearTimeout(timer);
	});
	onLive('wiki.updated', () => {
		if (!mirror?.enabled) return;
		clearTimeout(timer);
		timer = setTimeout(load, 4000);
	});

	const failed = $derived(!!mirror?.last_error);
	const Icon = $derived(failed ? CloudAlert : mirror?.pending ? CloudUpload : CloudCheck);
	const text = $derived.by(() => {
		if (!mirror) return '';
		if (failed) return t('mirror.failed');
		if (mirror.pending) return t('mirror.waiting');
		return mirror.last_push_at
			? t('mirror.ok', { when: formatRelative(mirror.last_push_at) })
			: t('mirror.never');
	});
</script>

{#if mirror?.enabled}
	<Popover side="top" label={text}>
		{#snippet trigger(props)}
			<button
				{...props}
				type="button"
				class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors hover:bg-hover touch:min-h-11 {failed
					? 'text-danger-text'
					: 'text-subtle hover:text-muted'}"
			>
				<Icon size={14} class="shrink-0" aria-hidden="true" />
				<span class="truncate">{text}</span>
			</button>
		{/snippet}
		<div class="flex w-72 flex-col gap-1.5 p-3 text-[0.8125rem] [overflow-wrap:anywhere]">
			<p class="text-fg">
				{t(failed ? 'mirror.failedHint' : 'mirror.explain', { remote: mirror.remote })}
			</p>
			{#if mirror.last_error}
				<p class="rounded-md bg-danger-soft px-2 py-1.5 font-mono text-xs text-danger-text">
					{mirror.last_error}
				</p>
			{/if}
		</div>
	</Popover>
{/if}
