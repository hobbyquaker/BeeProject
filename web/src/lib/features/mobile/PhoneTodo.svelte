<script lang="ts">
	/** "Aufgaben": what is next for me. The data and the actions are the todo view's (task 14). */
	import { ChevronDown, Hand, X } from '@lucide/svelte';
	import { flip } from 'svelte/animate';
	import { cubicOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { fade, fly, slide } from 'svelte/transition';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Button, ErrorState, IconButton, SegmentedControl, Skeleton } from '$lib/components/ui';
	import { AskButton, assistantMessages } from '$lib/features/assistant';
	import BlockedItem from '$lib/features/todo/BlockedItem.svelte';
	import { parseFilter, type TodoFilter } from '$lib/features/todo/logic';
	import { t as todo } from '$lib/features/todo/messages';
	import { TodoList } from '$lib/features/todo/todo.svelte';
	import TodoEmpty from '$lib/features/todo/TodoEmpty.svelte';
	import WaitingItem from '$lib/features/todo/WaitingItem.svelte';
	import { waitingText } from '$lib/features/contractors/provider';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { capture } from './capture.svelte';
	import { t } from './messages';
	import { frame, phone } from './phone.svelte';
	import TodoRow from './TodoRow.svelte';

	const list = new TodoList();
	const project = $derived(currentProject.project!);
	const projectId = $derived(project.id);
	const shared = $derived(currentProject.users.length > 1);

	/** "Mine" unless something else was asked for; alone in a project everything is mine anyway. */
	const filter = $derived.by<TodoFilter>(() => {
		if (!shared) return 'all';
		return parseFilter(
			page.url.searchParams.get('who') ?? phone.who.value ?? (currentProject.canEdit ? 'me' : 'all')
		);
	});
	const person = $derived(currentProject.users.find((u) => u.id === filter));

	$effect(() => list.open(projectId, filter));
	$effect(() => list.connect());
	$effect(() => frame.onRefresh(() => list.reload()));
	$effect(() => {
		if (currentProject.canEdit)
			return frame.onFab({ label: t('new.title'), run: () => capture.start() });
	});

	function setFilter(next: 'all' | 'me' | 'unassigned') {
		phone.who.value = next;
		if (!page.url.searchParams.has('who')) return;
		const url = new URL(page.url.href);
		url.searchParams.delete('who');
		void goto(url.pathname + url.search, { replace: true, reset: false });
	}

	let waitingOpen = $state(false);
	let blockedOpen = $state(false);
	const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);
</script>

<svelte:head><title>{t('tab.todo')} · BeeProject</title></svelte:head>

<div class="flex flex-col gap-3 px-3 pt-3 pb-28">
	{#if shared}
		<SegmentedControl
			class="grid! w-full grid-cols-3 [&>*]:justify-center"
			value={typeof filter === 'number' ? '' : filter}
			options={[
				{ value: 'me', label: t('who.me') },
				{ value: 'unassigned', label: t('who.unassigned') },
				{ value: 'all', label: t('who.all') }
			]}
			label={t('who.label')}
			onchange={(v) => v && setFilter(v)}
		/>
		{#if person}
			<Button class="self-start" iconRight={X} onclick={() => setFilter('me')}>
				{t('who.person', { name: person.name })}
			</Button>
		{/if}
	{/if}

	{#if list.error}
		<ErrorState error={list.error} onretry={() => list.reload()} />
	{:else if !list.loaded}
		<div class="flex flex-col gap-2.5" aria-busy="true">
			<Skeleton class="h-40 w-full rounded-2xl" />
			{#each [1, 2, 3] as n (n)}<Skeleton class="h-24 w-full rounded-2xl" />{/each}
		</div>
	{:else}
		{#if list.next.length === 0}
			<TodoEmpty
				{filter}
				waiting={list.blocked.length > 0}
				provider={list.waiting.length > 0}
				onshowall={() => setFilter('all')}
			/>
		{/if}
		<ol class="flex flex-col gap-2.5" aria-label={todo('todo.listLabel')}>
			{#each list.next as entry, i (entry.task.id)}
				<li
					animate:flip={{ duration: ms(380), easing: cubicOut }}
					in:fade={{ duration: ms(220) }}
					out:fly={{ duration: ms(260), x: 320, easing: cubicOut }}
				>
					<TodoRow {list} {entry} first={i === 0} showPerson={shared && filter !== 'me'} />
				</li>
			{/each}
		</ol>
		{#if list.next.length > 0}
			<AskButton
				size="md"
				variant="secondary"
				class="self-center"
				label={assistantMessages('ask.next')}
				question={assistantMessages('ask.next')}
			/>
		{/if}

		{#if list.next.length > 1 && currentProject.canEdit && phone.swipeHint.value !== 'seen'}
			<div
				class="flex items-center gap-3 rounded-2xl bg-sunken py-2 pr-1 pl-4 text-sm text-muted"
				out:slide={{ duration: ms(160) }}
			>
				<Hand size={20} class="shrink-0" aria-hidden="true" />
				<p class="min-w-0 flex-1 text-[0.8125rem] leading-snug">{t('todo.swipe')}</p>
				<IconButton
					icon={X}
					label={t('todo.gotIt')}
					tooltip={false}
					onclick={() => (phone.swipeHint.value = 'seen')}
				/>
			</div>
		{/if}

		{#if list.waiting.length > 0}
			<section class="mt-2">
				<h2>
					<button
						type="button"
						class="flex min-h-12 w-full items-center gap-2 rounded-xl px-2 py-1.5 text-left text-[0.9375rem] font-semibold text-muted active:bg-hover"
						aria-expanded={waitingOpen}
						onclick={() => (waitingOpen = !waitingOpen)}
					>
						<span class="min-w-0">
							{todo('waiting.title')}
							<span class="ml-1 font-normal text-subtle tabular">{list.waiting.length}</span>
							{#if !waitingOpen}
								<!-- The good news without a tap: who comes first. -->
								<span class="block truncate text-[0.8125rem] font-normal">
									{waitingText(list.waiting[0].commission, list.waiting[0].requested_count)}
								</span>
							{/if}
						</span>
						<ChevronDown
							size={20}
							class="ml-auto shrink-0 transition-transform duration-200 {waitingOpen
								? 'rotate-180'
								: ''}"
							aria-hidden="true"
						/>
					</button>
				</h2>
				{#if waitingOpen}
					<ul class="mt-1 flex flex-col gap-2" transition:slide={{ duration: ms(200) }}>
						{#each list.waiting as entry (entry.task.id)}
							<li><WaitingItem {entry} /></li>
						{/each}
					</ul>
				{/if}
			</section>
		{/if}

		{#if list.blocked.length > 0}
			<section class="mt-2">
				<h2>
					<button
						type="button"
						class="flex min-h-12 w-full items-center gap-2 rounded-xl px-2 text-left text-[0.9375rem] font-semibold text-muted active:bg-hover"
						aria-expanded={blockedOpen}
						onclick={() => (blockedOpen = !blockedOpen)}
					>
						{todo('blocked.title')}
						<span class="font-normal text-subtle tabular">{list.blocked.length}</span>
						<ChevronDown
							size={20}
							class="ml-auto transition-transform duration-200 {blockedOpen ? 'rotate-180' : ''}"
							aria-hidden="true"
						/>
					</button>
				</h2>
				{#if blockedOpen}
					<ul class="mt-1 flex flex-col gap-2" transition:slide={{ duration: ms(200) }}>
						{#each list.blocked as entry (entry.task.id)}
							<li><BlockedItem {entry} /></li>
						{/each}
					</ul>
				{/if}
			</section>
		{/if}
	{/if}
</div>
