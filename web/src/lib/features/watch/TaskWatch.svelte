<script lang="ts">
	/**
	 * "Watch" in the head of a task: who does, and the button. Pressing it while one is not
	 * watching starts it right away; what opens says what that means, why one is watching, and
	 * how to stop.
	 */
	import { Eye, EyeOff } from '@lucide/svelte';
	import type { Task } from '$lib/api';
	import { Avatar, AvatarStack, Button, Popover } from '$lib/components/ui';
	import { session } from '$lib/stores/session.svelte';
	import { t } from './messages';

	interface Props {
		task: Task;
		/** The title of the parent, for a subtask. */
		parentTitle?: string | null;
		open?: boolean;
		onchange: (on: boolean) => void;
	}
	let { task, parentTitle = null, open = $bindable(false), onchange }: Props = $props();

	/** Oneself first. */
	const watchers = $derived(
		[...task.watchers].sort((a, b) => Number(session.isMe(b.id)) - Number(session.isMe(a.id)))
	);
	const reason = $derived(t(`because.${task.watch_reason ?? 'manual'}`));

	// However it opens (mouse, keyboard, the shortcut): "Watch" watches.
	let wasOpen = false;
	$effect(() => {
		if (open && !wasOpen && !task.watching) onchange(true);
		wasOpen = open;
	});
</script>

{#if watchers.length > 0}
	<div role="group" aria-label={t('watchers')} class="mr-1 max-[359px]:hidden">
		<AvatarStack users={watchers} size="xs" max={3} />
	</div>
{/if}
<Popover bind:open align="end" label={t('title')} class="w-80 !p-0">
	{#snippet trigger(props)}
		<Button
			{...props}
			size="sm"
			variant="ghost"
			icon={Eye}
			title={task.watching ? reason : undefined}
			aria-label={task.watching ? t('watching') : t('watch')}
			class={task.watching ? 'text-accent-text!' : ''}
		>
			<span class="max-sm:hidden">{task.watching ? t('watching') : t('watch')}</span>
		</Button>
	{/snippet}
	<div class="flex flex-col gap-3 p-4 text-sm">
		<div role="status">
			{#if task.watching}
				<p class="font-semibold text-fg">{reason}</p>
				<p class="mt-1 text-muted">{t('meaning')}</p>
			{:else}
				<p class="font-semibold text-fg">{t('off')}</p>
				<p class="mt-1 text-muted">{t('offHint')}</p>
			{/if}
		</div>
		{#if parentTitle}
			<p class="text-[0.8125rem] text-muted">{t('subtask', { parent: parentTitle })}</p>
		{:else if task.subtasks.length > 0 && task.watch_reason !== 'project'}
			<p class="text-[0.8125rem] text-muted">{t('subtasks')}</p>
		{/if}
		{#if task.watching}
			<Button icon={EyeOff} onclick={() => onchange(false)}>{t('stop')}</Button>
		{:else}
			<Button icon={Eye} variant="primary" onclick={() => onchange(true)}>{t('watch')}</Button>
		{/if}
	</div>
	<div class="border-t border-line px-4 py-3">
		{#if watchers.length > 0}
			<h3 class="text-xs font-medium text-muted">{t('watchers')}</h3>
			<ul class="mt-2 flex flex-col gap-2">
				{#each watchers as user (user.id)}
					<li class="flex min-w-0 items-center gap-2 text-sm">
						<Avatar {user} size="xs" />
						<span class="truncate">
							{session.isMe(user.id) ? t('you', { name: user.name }) : user.name}
						</span>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="text-[0.8125rem] text-muted">{t('nobody')}</p>
		{/if}
	</div>
</Popover>
