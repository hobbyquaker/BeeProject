<script lang="ts">
	/**
	 * The status of a subtask in words, where it says something the mark alone does not (under
	 * way, or next), and the button that opens the menu of all statuses. Where there is no word, a
	 * small arrow appears when the row (`group/row`) is pointed at or focused.
	 */
	import { ChevronDown } from '@lucide/svelte';
	import { tick } from 'svelte';
	import type { Status, TaskSummary } from '$lib/api';
	import { Badge } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { t } from './messages';
	import StatusMenu from './StatusMenu.svelte';

	interface Props {
		task: TaskSummary;
		canEdit: boolean;
		open?: boolean;
		/** On a card of the board: smaller, and only what is under way is put in words. */
		compact?: boolean;
		tabindex?: number;
		onchange: (status: Status) => void;
	}
	let {
		task,
		canEdit,
		open = $bindable(false),
		compact = false,
		tabindex,
		onchange
	}: Props = $props();

	const status = $derived(currentProject.status(task.status_id));
	const name = $derived(status?.name ?? core(`category.${task.status_category}`));
	const worded = $derived(
		task.status_category === 'active' || (task.status_category === 'ready' && !compact)
	);
	/** A menu is only built when it is needed: a board has hundreds of these rows. */
	let used = $state(false);
	$effect.pre(() => {
		if (open) used = true;
	});
	// The menu gives the focus back only to what Tab can reach, which this button is not on a card.
	let button = $state<HTMLButtonElement>();
	let wasOpen = false;
	$effect(() => {
		const closed = wasOpen && !open;
		wasOpen = open;
		if (closed)
			void tick().then(() =>
				requestAnimationFrame(() => {
					const now = document.activeElement;
					if (now === document.body || now?.closest('[role=menu]'))
						button?.focus({ preventScroll: true });
				})
			);
	});
</script>

{#snippet chip()}
	<Badge
		color={task.status_category === 'active' ? status?.color || 'var(--cat-active)' : undefined}
		size={compact ? 'sm' : 'md'}
		class={compact ? 'max-w-20' : 'max-w-28'}
	>
		{name}
	</Badge>
{/snippet}

{#snippet trigger(props: Record<string, unknown>)}
	<!-- One button for both looks: it keeps the menu and the focus when the status changes. -->
	<button
		bind:this={button}
		{...props}
		type="button"
		{tabindex}
		data-status-button
		class="relative z-1 flex shrink-0 items-center justify-center gap-1 rounded-full text-subtle transition before:absolute hover:text-fg {compact
			? 'h-5 min-w-5 before:-inset-x-0.5 before:-inset-y-1 touch:before:-inset-x-3 touch:before:-inset-y-3'
			: 'h-6 min-w-6 before:-inset-x-1 before:-inset-y-1.5 touch:before:-inset-x-2.5 touch:before:-inset-y-2.5'} {worded
			? 'hover:brightness-95 data-[state=open]:brightness-95 dark:hover:brightness-125 dark:data-[state=open]:brightness-125'
			: compact
				? 'opacity-0 group-focus-within/row:opacity-100 group-hover/row:opacity-100 hover:bg-active data-[state=open]:bg-active data-[state=open]:opacity-100 touch:opacity-70'
				: 'hover:bg-active data-[state=open]:bg-active max-sm:-ml-1.5 max-sm:px-1.5 max-sm:text-muted sm:opacity-0 sm:group-hover/row:opacity-100 sm:focus-visible:opacity-100 sm:data-[state=open]:opacity-100 sm:touch:opacity-100'}"
		aria-label="{task.title}, {t('prop.status')}: {name}"
		title={t('shortcut.status')}
	>
		{#if worded}
			{@render chip()}
		{:else}
			{#if !compact}<span class="max-w-40 truncate text-xs sm:hidden">{name}</span>{/if}
			<ChevronDown size={14} class="shrink-0" aria-hidden="true" />
		{/if}
	</button>
{/snippet}

{#if !canEdit}
	{#if worded}{@render chip()}{/if}
{:else if used}
	<StatusMenu
		value={task.status_id}
		align={viewport.isMobile && !compact ? 'start' : 'end'}
		bind:open
		{onchange}
		{trigger}
	/>
{:else}
	{@render trigger({
		'aria-haspopup': 'menu',
		'aria-expanded': false,
		onclick: () => (open = true)
	})}
{/if}
