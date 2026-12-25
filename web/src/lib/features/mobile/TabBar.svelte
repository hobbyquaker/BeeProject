<script lang="ts">
	/**
	 * The areas of the phone layout (D-33), always in reach of the thumb: side by side at the bottom, or
	 * one below the other as a rail when the phone lies on its side. A tab leads to where one was
	 * in its area. The assistant has one only when there is an assistant.
	 */
	import { BookOpen, Ellipsis, FolderKanban, Sparkles } from '@lucide/svelte';
	import { page } from '$app/state';
	import { CountBadge, type IconComponent } from '$lib/components/ui';
	import { assistant } from '$lib/features/assistant';
	import { session } from '$lib/stores/session.svelte';
	import { notifications } from '$lib/features/notifications/notifications.svelte';
	import { isWriting } from '$lib/features/wiki/text';
	import { areaOf, phoneView, type Area } from './layout';
	import { t } from './messages';
	import { phone } from './phone.svelte';

	/** `null`: somebody without a project. */
	let { projectKey, rail = false }: { projectKey: string | null; rail?: boolean } = $props();

	const icons: Record<Area, IconComponent> = {
		project: FolderKanban,
		wiki: BookOpen,
		assistant: Sparkles,
		more: Ellipsis
	};
	/** What the server said the last time holds until it answers, so the tabs do not move. */
	/** Without an answer the tab keeps its place, but not after a start without a connection. */
	const helps = $derived(
		assistant.status ? assistant.ready : phone.assistant.value === 'ready' && !session.restored
	);
	const areas = $derived<Area[]>([
		'project',
		'wiki',
		...(helps ? ['assistant' as const] : []),
		'more'
	]);
	/** The area of the page, over which the assistant may lie. */
	const below = $derived(areaOf(page.url.pathname));
	const current = $derived<Area>(assistant.open ? 'assistant' : below);

	const more = $derived(projectKey ? `/m/${projectKey}/more` : '/m/more');
	const hrefs = $derived({
		project: projectKey ? `/m/${projectKey}/${phone.lastView(projectKey)}` : '/m',
		// In the wiki the tab leads out of a page, to the overview.
		wiki: (below !== 'wiki' && phone.wikiPath.value) || '/wiki',
		more
	});

	/** On the first page of the area already: then a tap leads to its top. */
	const atRoot = $derived(
		below === 'project'
			? phoneView(page.url.pathname) !== null
			: below === 'wiki'
				? isWriting(page.url) || /^\/wiki\/?$/.test(page.url.pathname)
				: page.url.pathname === more
	);
	function onclick(e: MouseEvent, id: Area) {
		if (id !== below || e.metaKey || e.ctrlKey) return;
		if (assistant.open) {
			// The page is still there as one left it.
			e.preventDefault();
			assistant.hide();
		} else if (atRoot && !page.url.searchParams.has('task')) {
			e.preventDefault();
			for (const place of ['main', 'wiki-scroll'])
				document.getElementById(place)?.scrollTo({ top: 0, behavior: 'smooth' });
		}
	}
	const look = (on: boolean) =>
		`group flex w-full flex-col items-center justify-center gap-0.5 font-medium select-none [-webkit-touch-callout:none] focus-visible:-outline-offset-2 ${rail ? 'relative h-12 text-2xs leading-3.5 before:absolute before:inset-x-0 before:inset-y-0 in-[li:first-child]:before:-top-[calc(var(--safe-top)+0.25rem)]' : 'h-full text-xs leading-4'} ${on ? 'text-fg' : 'text-muted'}`;
</script>

{#snippet face(id: Area, on: boolean)}
	{const Icon = $derived(icons[id])}
	{const unread = $derived(id === 'more' ? notifications.unread : 0)}
	<span
		class="relative flex {rail
			? 'h-6 w-11'
			: 'h-7 w-16'} items-center justify-center rounded-full transition-colors duration-200 {on
			? 'bg-accent text-on-accent'
			: 'group-active:bg-hover'}"
	>
		<Icon size={rail ? 18 : 21} strokeWidth={on ? 2.2 : 1.9} aria-hidden="true" />
		{#if unread > 0}
			<span
				class="absolute -top-1 {rail ? 'left-6' : 'left-9'} rounded-full ring-2 ring-surface"
				aria-hidden="true"
			>
				<CountBadge count={unread} />
			</span>
		{/if}
	</span>
	<span class="max-w-full truncate px-0.5">{t(`area.${id}`)}</span>
	{#if unread > 0}<span class="sr-only">, {t('tab.unread', { count: unread })}</span>{/if}
{/snippet}

<ul
	class={rail
		? 'flex w-14 flex-col gap-0.5 py-1'
		: 'mx-auto grid h-14 max-w-lg auto-cols-fr grid-flow-col'}
	aria-label={t('tab.label')}
>
	{#each areas as id (id)}
		{const on = $derived(current === id)}
		<li class="min-w-0">
			{#if id === 'assistant'}
				<button
					type="button"
					aria-current={on ? 'page' : undefined}
					onclick={() => assistant.show({ from: 'tab', write: false })}
					class={look(on)}
				>
					{@render face(id, on)}
				</button>
			{:else}
				<a
					href={hrefs[id]}
					aria-current={on ? 'page' : undefined}
					onclick={(e) => onclick(e, id)}
					class={look(on)}
				>
					{@render face(id, on)}
				</a>
			{/if}
		</li>
	{/each}
</ul>
