<script lang="ts">
	/**
	 * The command palette (Ctrl/Cmd+K, the search field in the top bar): tasks, projects, places
	 * and commands in one list, all by keyboard. Mounted once by the app layout; opens through
	 * `ui.paletteOpen`. More results and commands: `sources.svelte.ts`.
	 */
	import { CircleAlert, Plus, Search } from '@lucide/svelte';
	import { Dialog as D } from 'bits-ui';
	import { tick, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, type TaskSummary } from '$lib/api';
	import { projectHref } from '$lib/components/shell/nav';
	import { Kbd, Spinner, toast } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { onLive } from '$lib/stores/live.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { ui } from '$lib/stores/ui.svelte';
	import { buildCommands } from './commands';
	import { t } from './messages';
	import { newTask } from './new-task.svelte';
	import NewTaskDialog from './NewTaskDialog.svelte';
	import PaletteRow from './PaletteRow.svelte';
	import { titleOf } from '$lib/features/task/title';
	import { recent } from './recent.svelte';
	import { arrange, projectItem, type ResultGroup } from './results';
	import { palette, type Command, type PaletteItem, type Section } from './sources.svelte';
	import { taskItem, taskSource } from './tasks-source';
	import { hasWiki, wikiSource } from './wiki-source';

	const uid = $props.id();
	/** How long to wait for the next letter before asking the server. */
	const PAUSE = 120;

	let query = $state('');
	let selected = $state<string | null>(null);
	let input = $state<HTMLInputElement | null>(null);
	let list = $state<HTMLElement | null>(null);

	const q = $derived(query.trim());
	const sources = $derived([taskSource, ...(hasWiki ? [wikiSource] : []), ...palette.sources]);

	// ── what was opened, for the next time ──
	$effect(() => {
		const project = currentProject.project;
		if (!project) return;
		const { key, name: label, id: objectId, archived } = project;
		untrack(() => {
			if (archived) return;
			recent.setProject(key);
			recent.add({ kind: 'project', id: key, label, objectId });
		});
	});
	$effect(() => {
		const ref = taskPanel.ref;
		const task = ref ? tasks.byRef(ref) : undefined;
		if (!task) return;
		const label = titleOf(task);
		const objectId = task.id;
		untrack(() => recent.add({ kind: 'task', id: task.ref, label, objectId }));
	});
	onLive('task.deleted', (e) => recent.forget('task', e.task_id));
	onLive('project.deleted', (e) => recent.forget('project', e.project_id));

	// ── the server's part ──
	/** Per source: the results and the query they answer. They stay up until newer ones arrive. */
	let found = $state.raw<Record<string, { query: string; items: PaletteItem[] }>>({});
	let waiting = $state(0);
	let failed = $state(false);

	$effect(() => {
		const text = q;
		const from = sources;
		if (!ui.paletteOpen || !text) {
			found = {};
			waiting = 0;
			failed = false;
			return;
		}
		const ctl = new AbortController();
		waiting = from.length;
		const timer = setTimeout(() => {
			failed = false;
			for (const source of from)
				void source
					.search(text, { signal: ctl.signal })
					.then((items) => {
						if (!ctl.signal.aborted) found = { ...found, [source.id]: { query: text, items } };
					})
					.catch(() => {
						if (ctl.signal.aborted) return;
						failed = true;
						found = { ...found, [source.id]: { query: text, items: [] } };
					})
					.finally(() => {
						if (!ctl.signal.aborted) waiting--;
					});
		}, PAUSE);
		return () => {
			clearTimeout(timer);
			ctl.abort();
		};
	});

	/** A first visit has nothing recent: show what changed last instead. */
	let changed = $state.raw<TaskSummary[]>([]);
	$effect(() => {
		if (!ui.paletteOpen || untrack(() => recents.length > 0)) return;
		const ctl = new AbortController();
		api.tasks
			.search('', { limit: 5, signal: ctl.signal })
			.then((items) => (changed = items))
			.catch(() => {});
		return () => ctl.abort();
	});

	// ── the list ──
	const commands = $derived(ui.paletteOpen ? buildCommands() : []);
	const projectItems = $derived(projects.list.map((p) => projectItem(p, projectHref(p.key))));

	const recents = $derived.by(() => {
		const items: PaletteItem[] = [];
		for (const entry of recent.entries) {
			// What is open right now is no place to go to.
			if (entry.kind === 'task' && entry.id === taskPanel.ref) continue;
			if (entry.kind === 'project' && entry.id === currentProject.key) continue;
			const item =
				entry.kind === 'project'
					? projectItems.find((p) => p.id === `project:${entry.id}`)
					: sources.find((s) => s.id === entry.kind)?.recall?.(entry);
			if (item) items.push(item);
			if (items.length === 5) break;
		}
		return items;
	});

	const start = $derived.by((): ResultGroup[] => {
		const section = (id: Section): Command[] =>
			commands.filter((c) => c.section === id && !c.searchOnly);
		const shown = new Set(recents.map((r) => r.id));
		return [
			recents.length > 0
				? { id: 'recent', label: t('group.recent'), items: recents }
				: { id: 'recent', label: t('group.changed'), items: changed.map((x) => taskItem(x)) },
			{ id: 'actions', label: t('group.actions'), items: section('actions') },
			{ id: 'go', label: t('group.go'), items: section('go') },
			{
				id: 'projects',
				label: t('group.projects'),
				items: projectItems.filter(
					(p) => !shown.has(p.id) && p.id !== `project:${currentProject.key}`
				)
			},
			{ id: 'account', label: t('group.account'), items: section('account') }
		].filter((g) => g.items.length > 0);
	});

	const createId = 'create-task';
	const groups = $derived.by((): ResultGroup[] => {
		if (!q) return start;
		const out = arrange(
			q,
			{ commands, projects: projectItems },
			sources.map((s) => ({ id: s.id, label: s.label(), items: found[s.id]?.items ?? [] })),
			{ commands: t('group.commands'), projects: t('group.projects') }
		);
		// What was typed may as well be the thing to remember.
		if (newTask.projects.length > 0)
			out.push({
				id: 'create',
				label: t('group.create'),
				items: [
					{
						id: createId,
						label: t('create', { title: q }),
						icon: Plus,
						run: () => newTask.open({ title: q })
					}
				]
			});
		return out;
	});
	const flat = $derived(groups.flatMap((g) => g.items));
	const active = $derived(flat.find((i) => i.id === selected) ?? flat[0]);
	const onlyCreate = $derived(q !== '' && flat.every((i) => i.id === createId));

	const optionId = (item: PaletteItem) => `${uid}-${item.id.replace(/[^\w-]/g, '_')}`;

	function select(item: PaletteItem | undefined) {
		if (!item) return;
		selected = item.id;
		void tick().then(() =>
			document.getElementById(optionId(item))?.scrollIntoView({ block: 'nearest' })
		);
	}

	function step(by: 1 | -1) {
		if (flat.length === 0) return;
		const at = active ? flat.indexOf(active) : -1;
		select(flat[(at + by + flat.length) % flat.length]);
		// The first row takes its heading along.
		if (at + by === flat.length || at + by === 0) list?.scrollTo({ top: 0 });
	}

	// ── running ──
	/** Enter was faster than the server: run the first result once it is there. */
	let queued = $state(false);

	/** Is this what the query means, or only what is left from the letters before? */
	function settled(item: PaletteItem | undefined): item is PaletteItem {
		if (!item) return false;
		if (waiting === 0 || !q || selected === item.id) return true;
		if (item.id === createId) return false;
		const source = sources.find((s) => found[s.id]?.items.some((i) => i.id === item.id));
		return !source || found[source.id].query === q;
	}

	let returnFocus = true;
	async function run(item: PaletteItem, newTab = false) {
		if (item.recent) recent.add(item.recent);
		if (newTab && item.href) {
			window.open(item.href, '_blank', 'noopener');
			return;
		}
		returnFocus = false;
		ui.paletteOpen = false;
		await tick();
		try {
			await (item.run ? item.run() : item.href ? goto(item.href) : undefined);
		} catch (e) {
			toast.error(e);
		}
	}

	$effect(() => {
		if (queued && waiting === 0) {
			queued = false;
			const item = untrack(() => active);
			if (item) void run(item);
		}
	});

	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			queued = false;
			step(e.key === 'ArrowDown' ? 1 : -1);
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (e.repeat) return;
			const item = active;
			if (settled(item)) void run(item, e.ctrlKey || e.metaKey);
			else queued = waiting > 0;
		}
	}

	$effect(() => {
		if (!ui.paletteOpen) return;
		query = '';
		selected = null;
		queued = false;
		returnFocus = true;
	});
</script>

<D.Root bind:open={ui.paletteOpen}>
	<D.Portal>
		<D.Overlay
			class="fixed inset-0 z-50 bg-overlay backdrop-blur-[2px] data-[state=closed]:animate-fade-out data-[state=open]:animate-fade-in"
		/>
		<D.Content
			onOpenAutoFocus={(e) => {
				e.preventDefault();
				input?.focus();
			}}
			onCloseAutoFocus={(e) => {
				// What was run decides where the focus goes (a dialog, a view, the task panel).
				if (!returnFocus) e.preventDefault();
			}}
			class="fixed z-50 flex flex-col overflow-hidden bg-raised shadow-lg outline-none
			max-sm:inset-0 max-sm:pt-safe max-sm:data-[state=closed]:animate-fade-out max-sm:data-[state=open]:animate-fade-in
			sm:top-[min(14vh,8rem)] sm:left-1/2 sm:max-h-[min(calc(100dvh-10rem),34rem)] sm:w-[calc(100%-2rem)] sm:max-w-[42rem] sm:-translate-x-1/2 sm:rounded-xl sm:border sm:border-line sm:data-[state=closed]:animate-dialog-out sm:data-[state=open]:animate-dialog-in sm:low:top-[calc(var(--safe-top)+0.5rem)] sm:low:max-h-[calc(100dvh-var(--safe-top)-var(--keyboard,0px)-1rem)]"
		>
			<D.Title class="sr-only">{t('title')}</D.Title>
			<div class="flex shrink-0 items-center gap-3 border-b border-line pr-3 pl-5">
				{#if waiting > 0}
					<Spinner size={18} label={t('searching')} class="shrink-0 text-subtle" />
				{:else}
					<Search size={18} class="shrink-0 text-subtle" aria-hidden="true" />
				{/if}
				<input
					bind:this={input}
					bind:value={query}
					{onkeydown}
					oninput={() => {
						selected = null;
						queued = false;
						list?.scrollTo({ top: 0 });
					}}
					type="text"
					role="combobox"
					aria-expanded="true"
					aria-autocomplete="list"
					aria-controls="{uid}-list"
					aria-activedescendant={active ? optionId(active) : undefined}
					aria-label={t('title')}
					placeholder={t('placeholder')}
					autocomplete="off"
					autocapitalize="off"
					spellcheck="false"
					enterkeyhint="go"
					class="h-14 min-w-0 flex-1 bg-transparent text-base text-fg outline-none placeholder:text-subtle"
				/>
				<D.Close
					class="shrink-0 rounded-md px-2 py-1.5 text-sm font-medium text-accent-text hover:bg-hover sm:hidden touch:min-h-11"
				>
					{core('common.cancel')}
				</D.Close>
				<Kbd keys="Esc" class="max-sm:hidden" />
			</div>

			<div
				bind:this={list}
				id="{uid}-list"
				role="listbox"
				aria-label={t('title')}
				class="min-h-0 flex-1 overflow-y-auto overscroll-contain p-2"
			>
				{#if failed}
					<p class="flex items-center gap-2 px-3 py-2 text-[0.8125rem] text-muted" role="status">
						<CircleAlert size={15} class="shrink-0 text-danger" aria-hidden="true" />
						{t('failed')}
					</p>
				{:else if onlyCreate && waiting === 0}
					<p class="px-3 pt-3 pb-2 text-sm text-muted" role="status">
						{t('nothing', { query: q })}
					</p>
				{/if}
				{#each groups as group (group.id)}
					<div role="group" aria-labelledby="{uid}-g-{group.id}" class="mb-1.5 last:mb-0">
						<div
							id="{uid}-g-{group.id}"
							class="px-3 pt-2 pb-1 text-xs font-medium text-subtle select-none"
						>
							{group.label}
						</div>
						{#each group.items as item (item.id)}
							<PaletteRow
								{item}
								id={optionId(item)}
								active={item.id === active?.id}
								onpoint={() => (selected = item.id)}
								onpick={(e) => void run(item, e.ctrlKey || e.metaKey)}
							/>
						{/each}
					</div>
				{/each}
			</div>

			<div
				class="flex shrink-0 items-center gap-4 border-t border-line bg-surface px-5 py-2 text-xs text-subtle touch:hidden"
				aria-hidden="true"
			>
				<span class="flex items-center gap-1.5"><Kbd keys="↑ ↓" />{t('foot.move')}</span>
				<span class="flex items-center gap-1.5"><Kbd keys="↵" />{t('foot.open')}</span>
				{#if active?.href}
					<span class="flex items-center gap-1.5"><Kbd keys="Mod ↵" />{t('foot.tab')}</span>
				{/if}
			</div>
		</D.Content>
	</D.Portal>
</D.Root>

<NewTaskDialog />
