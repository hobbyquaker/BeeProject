<script lang="ts">
	/**
	 * One notification: who, what, which task, when. Opens the task. Changes to a watched task
	 * stand under its title, the newest three in the order they happened.
	 */
	import { AtSign, CircleCheckBig, Eye, MessageCircle, UserRoundPlus } from '@lucide/svelte';
	import type { NotificationKind } from '$lib/api';
	import { Avatar, TaskRef, Tooltip } from '$lib/components/ui';
	import type { IconComponent } from '$lib/components/ui/types';
	import { taskHref } from '$lib/features/palette/open-task';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { formatDateTime, formatRelative } from '$lib/i18n/index.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from './messages';
	import { changeParts, notifications, sentence, type Row } from './notifications.svelte';

	let { row }: { row: Row } = $props();
	const n = $derived(row.n);
	const read = () => row.ids.forEach((id) => void notifications.markRead(id));

	const icons: Record<NotificationKind, IconComponent> = {
		assigned: UserRoundPlus,
		commented: MessageCircle,
		mentioned: AtSign,
		unblocked: CircleCheckBig,
		changed: Eye
	};
	const colors: Record<NotificationKind, string> = {
		assigned: 'bg-info',
		commented: 'bg-muted',
		mentioned: 'bg-warning',
		unblocked: 'bg-success',
		changed: 'bg-subtle'
	};
	const Icon = $derived(icons[n.kind]);
	const SHOWN = 3;
	const changes = $derived(n.kind === 'changed' ? row.all.slice(0, SHOWN).reverse() : []);
	const task = $derived(tasks.get(n.task.id) ?? n.task);

	function onclick(e: MouseEvent) {
		if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) {
			read();
			return; // the browser opens it in a new tab
		}
		e.preventDefault();
		read();
		void notifications.open(n);
	}
</script>

<li class="group relative">
	<a
		href={taskHref(task.ref)}
		{onclick}
		class="flex gap-3 rounded-lg py-2.5 pr-9 pl-2.5 transition-colors hover:bg-hover focus-visible:-outline-offset-2"
	>
		<span class="relative h-fit shrink-0">
			<Avatar user={n.actor} size="md" />
			<span
				class="absolute -right-1 -bottom-1 flex size-4.5 items-center justify-center rounded-full text-raised ring-2 ring-raised {colors[
					n.kind
				]}"
			>
				<Icon size={11} strokeWidth={2.5} aria-hidden="true" />
			</span>
		</span>
		<span class="min-w-0 flex-1">
			{#if n.kind === 'changed'}
				<span
					class="block text-[0.8125rem] leading-5 {n.read ? 'text-muted' : 'font-semibold text-fg'}"
				>
					<TaskTitle {task} parentClass="font-normal {n.read ? 'text-subtle' : 'text-muted'}" />
					{#if !n.read}<span class="sr-only">({t('unread')})</span>{/if}
				</span>
				{#if row.all.length > SHOWN}
					<span class="block text-[0.8125rem] leading-5 text-subtle">
						{t('earlier', { count: row.all.length - SHOWN })}
					</span>
				{/if}
				{#each changes as c (c.id)}
					<span
						class="block text-[0.8125rem] leading-5 break-words {n.read ? 'text-muted' : 'text-fg'}"
					>
						{#each changeParts(c) as part, i (i)}{#if part.strong}<span class="font-medium">
									{part.text}
								</span>{:else}{part.text}{/if}{/each}
					</span>
				{/each}
			{:else}
				<span
					class="block text-[0.8125rem] leading-5 {n.read ? 'text-muted' : 'font-semibold text-fg'}"
				>
					{sentence(n, row.ids.length)}
					{#if !n.read}<span class="sr-only">({t('unread')})</span>{/if}
				</span>
				<span class="block text-[0.8125rem] leading-5 {n.read ? 'text-muted' : 'text-fg'}">
					<TaskTitle {task} parentClass={n.read ? 'text-subtle' : 'text-muted'} />
				</span>
			{/if}
			<span class="mt-0.5 flex items-center gap-1.5 text-xs text-subtle">
				<TaskRef ref={task.ref} />
				<span aria-hidden="true">·</span>
				<time datetime={n.created_at} title={formatDateTime(n.created_at)}>
					{formatRelative(n.created_at)}
				</time>
			</span>
		</span>
	</a>
	{#if !n.read}
		<span class="absolute top-1/2 right-1 -translate-y-1/2">
			<Tooltip text={t('read')} side="left">
				<button
					type="button"
					aria-label={t('read')}
					class="flex size-7 items-center justify-center rounded-md hover:bg-active touch:size-10"
					onclick={read}
				>
					<span class="size-2 rounded-full bg-accent" aria-hidden="true"></span>
				</button>
			</Tooltip>
		</span>
	{/if}
</li>
