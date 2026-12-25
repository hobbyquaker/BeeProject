<script lang="ts">
	/**
	 * The views of the project in one line at the top: tap one, or push the line sideways for the rest.
	 * Words only, with a line below the current one: what looks like a pill further down (the board's
	 * columns, the shops) is a choice inside a view. On its side the words stand at the top of the screen, and
	 * their links reach up to its edge.
	 */
	import { ALL, allProjectViews } from '$lib/components/shell';
	import { t as core } from '$lib/i18n/index.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { barPad, barScroll, place } from './bar';
	import { viewsOf, type PhoneView } from './layout';
	import { t, viewName } from './messages';

	let { projectKey, view }: { projectKey: string; view: PhoneView } = $props();

	const views = $derived(viewsOf(projectKey));
	const project = $derived(projects.byKey(projectKey));
	const name = $derived(
		projectKey === ALL ? core('nav.allProjects') : (project?.name ?? projectKey)
	);
	const open = $derived(
		project ? tasks.inProject(project.id).reduce((n, x) => n + x.open_decision_count, 0) : 0
	);

	let bar = $state<HTMLElement>();
	let more = $state({ left: false, right: false });
	function look() {
		if (!bar) return;
		const rest = bar.scrollWidth - bar.clientWidth - bar.scrollLeft;
		more = { left: bar.scrollLeft > 2, right: rest > 2 };
	}

	/** The current view to the middle, gently when one goes from view to view. */
	function settle(behavior: 'smooth' | 'instant') {
		if (!bar) return;
		const words = [...bar.querySelectorAll<HTMLElement>('[data-face]')].map((face) => ({
			width: face.offsetWidth,
			word: (face.firstElementChild as HTMLElement).offsetWidth
		}));
		const pad = barPad(words, 8, bar.clientWidth);
		bar.style.setProperty('--pad', `${pad}px`);
		const items = place(words, 8, pad);
		bar.scrollTo({
			left: barScroll(items, views.indexOf(view), bar.clientWidth),
			behavior
		});
	}
	let settled: PhoneView | null = null;
	$effect(() => {
		const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
		settle(settled === null || settled === view || calm ? 'instant' : 'smooth');
		settled = view;
	});
	// The width of the words changes with the font, the language and the number at "Decide".
	$effect(() => {
		if (!bar) return;
		const watch = new ResizeObserver(() => {
			settle('instant');
			look();
		});
		watch.observe(bar);
		watch.observe(bar.firstElementChild!);
		return () => watch.disconnect();
	});

	/** A tap on the view one is in leads back to the top. */
	function onclick(e: MouseEvent, id: PhoneView) {
		if (id !== view) return;
		e.preventDefault();
		document.getElementById('main')?.scrollTo({ top: 0, behavior: 'smooth' });
	}

	const mask = $derived(
		`linear-gradient(to right, ${more.left ? 'transparent, black 1.75rem' : 'black'}, ${more.right ? 'black calc(100% - 1.75rem), transparent' : 'black'})`
	);
</script>

<nav aria-label={t('views.label', { name })} class="min-w-0 flex-1 content-end self-stretch">
	<div
		bind:this={bar}
		class="relative [scrollbar-width:none] overflow-x-auto overscroll-x-contain [--pad:0.75rem] lying:-mt-(--safe-top)"
		style:mask-image={mask}
		onscroll={look}
	>
		<ul class="flex w-max px-2">
			{#each views as id (id)}
				{const on = $derived(id === view)}
				{const name = $derived(
					viewName(id) ?? core(allProjectViews.find((v) => v.view === id)!.label)
				)}
				<li class="shrink-0">
					<a
						href="/m/{projectKey}/{id}"
						aria-current={on ? 'page' : undefined}
						onclick={(e) => onclick(e, id)}
						class="relative flex h-11 items-center px-(--pad) text-[0.9375rem] select-none [-webkit-touch-callout:none] focus-visible:-outline-offset-2 lying:h-[calc(2rem+var(--safe-top))] lying:pt-(--safe-top) lying:text-sm {on
							? 'font-semibold text-fg after:absolute after:inset-x-(--pad) after:bottom-0 after:h-[3px] after:rounded-t-full after:bg-accent'
							: 'font-medium text-muted active:text-fg'}"
					>
						<!-- As wide as when it is the current one, so the others stay where they are. -->
						<span data-face class="flex items-center gap-1.5">
							<span class="grid justify-items-center">
								<span class="col-start-1 row-start-1">{name}</span>
								<span class="invisible col-start-1 row-start-1 font-semibold" aria-hidden="true">
									{name}
								</span>
							</span>
							{#if id === 'decisions' && open > 0}
								<span
									class="flex h-4.5 min-w-4.5 items-center justify-center rounded-full bg-sunken px-1 text-[0.6875rem] leading-none font-semibold text-fg tabular"
									aria-hidden="true"
								>
									{open > 99 ? '99+' : open}
								</span>
								<span class="sr-only">, {t('tab.openDecisions', { count: open })}</span>
							{/if}
						</span>
					</a>
				</li>
			{/each}
		</ul>
	</div>
</nav>
