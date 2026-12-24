<script lang="ts">
	/**
	 * Mounted once by the app layout: listens for the shortcuts of `registry.svelte.ts`, shows what
	 * can follow after the first key of a sequence ("G …"), and the cheat sheet on `?`.
	 */
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		allProjectViews,
		projectHref,
		viewFromPath,
		type NavItem
	} from '$lib/components/shell/nav';
	import { Kbd } from '$lib/components/ui';
	import { assistant, assistantMessages } from '$lib/features/assistant';
	import { newTask } from '$lib/features/palette/new-task.svelte';
	import { homeProjectKey } from '$lib/features/palette/recent.svelte';
	import { hasWiki } from '$lib/features/palette/wiki-source';
	import { t as core } from '$lib/i18n/index.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { ui } from '$lib/stores/ui.svelte';
	import CheatSheet from './CheatSheet.svelte';
	import { advance, carrying, overlay, readKey, SEQUENCE_TIMEOUT, takesText } from './keys';
	import { t } from './messages';
	import { shortcuts, useShortcuts } from './registry.svelte';

	const withKeys = allProjectViews.filter((v): v is NavItem & { shortcut: string } => !!v.shortcut);

	useShortcuts(() => ({
		id: 'general',
		title: () => t('group.general'),
		items: [
			{
				keys: 'Mod K',
				label: () => t('palette'),
				run: () => (ui.paletteOpen = true),
				inFields: true
			},
			{ keys: 'C', label: () => t('newTask'), run: () => newTask.open() },
			{ keys: '/', label: () => t('filter'), run: focusFilter },
			{ keys: '?', label: () => t('help'), run: () => (shortcuts.helpOpen = true) },
			{ keys: 'Esc', label: () => t('close') }
		]
	}));
	useShortcuts(() => ({
		id: 'go',
		title: () => t('group.go'),
		items: [
			{ keys: 'G H', label: () => t('home'), run: () => void goto('/') },
			...withKeys.map((v) => ({
				keys: v.shortcut,
				label: () => core(v.label),
				enabled: () => homeProjectKey() !== null,
				run: () => void goto(projectHref(homeProjectKey()!, v.view))
			})),
			{
				keys: 'G W',
				label: () => t('wiki'),
				enabled: () => hasWiki,
				run: () => void goto('/wiki')
			},
			{
				keys: 'G A',
				label: () => assistantMessages('title'),
				enabled: () => assistant.ready,
				run: () => assistant.show()
			}
		]
	}));

	/** The filter field of the view; where there is none, searching everything is the next best. */
	function focusFilter() {
		const fields = document.querySelectorAll<HTMLInputElement>('#main input[type=search]');
		const field = [...fields].find((f) => !f.disabled && f.getClientRects().length > 0);
		if (field) {
			field.focus();
			field.select();
		} else ui.paletteOpen = true;
	}

	// ── keys ──
	let pending = $state.raw<string[]>([]);
	let hint = $state(false);
	let timers: ReturnType<typeof setTimeout>[] = [];
	let pointerDown = false;

	function setPending(keys: string[]) {
		timers.forEach(clearTimeout);
		timers = [];
		pending = keys;
		hint = false;
		if (keys.length === 0) return;
		// Who knows the keys never sees the hint; who hesitates gets help, and more time to read it.
		timers = [
			setTimeout(() => (hint = true), 450),
			setTimeout(() => setPending([]), SEQUENCE_TIMEOUT + 2500)
		];
	}

	const followers = $derived(
		pending.length === 0
			? []
			: shortcuts.active
					.map((s) => ({ s, keys: s.keys.split(' ') }))
					.filter(
						({ keys }) =>
							keys.length > pending.length && pending.every((k, i) => keys[i].toLowerCase() === k)
					)
					.map(({ s, keys }) => ({ key: keys[pending.length], label: s.label() }))
	);

	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing || e.defaultPrevented) return;
		const input = readKey(e);
		if (!input) return;
		if (pending.length > 0 && e.key === 'Escape') {
			e.preventDefault();
			setPending([]);
			return;
		}
		const over = overlay(taskPanel.ref !== null);
		if (input.mod && input.key === 'k' && ui.paletteOpen) {
			e.preventDefault();
			ui.paletteOpen = false;
			return;
		}
		const typing = takesText(e.target);
		const quiet = e.repeat || pointerDown || shortcuts.held || over === 'modal' || carrying();
		const candidates = shortcuts.active.filter((s) => !typing || s.inFields);
		const step = advance(typing ? [] : pending, input, candidates);
		if (quiet) {
			// The browser's own meaning of Ctrl+K (its address bar) would only confuse here.
			if (input.mod && step.match) e.preventDefault();
			setPending([]);
			return;
		}
		// A wrong second key is used up as well, or it would mean something on its own.
		if (step.match || step.pending.length > 0 || pending.length > 0) e.preventDefault();
		setPending(step.pending);
		step.match?.run();
	}

	/**
	 * The second key of a sequence belongs to it, before anybody else: the task panel listens for
	 * letters on the window too, and "G D" is not its D. (This listener was there first.)
	 */
	function onkeydowncapture(e: KeyboardEvent) {
		if (pending.length === 0) return;
		onkeydown(e);
		if (e.defaultPrevented) e.stopImmediatePropagation();
	}

	onMount(() => {
		const down = () => {
			pointerDown = true;
			setPending([]);
		};
		const up = () => (pointerDown = false);
		window.addEventListener('pointerdown', down, true);
		for (const type of ['pointerup', 'pointercancel', 'dragend', 'blur'])
			window.addEventListener(type, up, true);
		return () => {
			setPending([]);
			window.removeEventListener('pointerdown', down, true);
			for (const type of ['pointerup', 'pointercancel', 'dragend', 'blur'])
				window.removeEventListener(type, up, true);
		};
	});
</script>

<svelte:window {onkeydown} {onkeydowncapture} />

{#if hint && followers.length > 0}
	<div
		class="pointer-events-none fixed inset-x-0 bottom-6 z-[80] flex justify-center px-4"
		role="status"
	>
		<div
			class="flex max-w-3xl animate-pop-in flex-wrap items-center justify-center gap-x-4 gap-y-2 rounded-xl border border-line bg-raised px-4 py-2.5 text-[0.8125rem] text-muted shadow-lg"
		>
			<span class="font-semibold text-fg">{t('goTo')}</span>
			{#each followers as f (f.key)}
				<span class="inline-flex items-center gap-1.5"><Kbd keys={f.key} />{f.label}</span>
			{/each}
		</div>
	</div>
{/if}

<CheatSheet view={viewFromPath(page.url.pathname)} />
