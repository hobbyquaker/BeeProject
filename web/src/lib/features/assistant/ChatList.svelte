<script lang="ts">
	/** The person's conversations, newest first. */
	import { SquarePen } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { Popover, Spinner } from '$lib/components/ui';
	import { formatRelative } from '$lib/i18n/index.svelte';
	import { chat } from './chat.svelte';
	import { t } from './messages';

	interface Props {
		trigger: Snippet<[Record<string, unknown>]>;
		align?: 'start' | 'end';
	}
	let { trigger, align = 'start' }: Props = $props();
	let open = $state(false);

	const row =
		'flex min-h-9 w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-sm hover:bg-hover touch:min-h-11';
	function pick(run: () => unknown) {
		open = false;
		void run();
	}
</script>

<Popover bind:open {trigger} {align} label={t('chats.all')} class="w-80 p-1">
	<button type="button" class={row} onclick={() => pick(chat.fresh)}>
		<SquarePen size={15} class="shrink-0 text-muted" aria-hidden="true" />
		{t('chats.new')}
	</button>
	{#if chat.list.length}
		<ul class="mt-1 border-t border-line pt-1" aria-label={t('chats.all')}>
			{#each chat.list as c (c.id)}
				{const on = $derived(c.id === chat.current?.id)}
				<li>
					<button
						type="button"
						class="{row} {on ? 'bg-accent-soft font-medium' : ''}"
						aria-current={on ? 'true' : undefined}
						onclick={() => pick(() => (on ? undefined : chat.open(c.id)))}
					>
						<span class="min-w-0 flex-1 truncate">{c.title || t('chats.untitled')}</span>
						{#if c.running}
							<Spinner size={13} label={t('chats.running')} />
						{:else}
							<span class="shrink-0 text-xs text-subtle">{formatRelative(c.last)}</span>
						{/if}
					</button>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="px-2.5 py-2 text-[0.8125rem] text-subtle">{t('chats.none')}</p>
	{/if}
</Popover>
