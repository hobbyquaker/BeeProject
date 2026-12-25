<script lang="ts" module>
	import type { IconComponent } from '$lib/components/ui';

	export interface SettingsNavItem<T extends string = string> {
		id: T;
		label: string;
		icon: IconComponent;
		/** A number next to the label. */
		count?: number;
	}
</script>

<script lang="ts" generics="T extends string">
	/**
	 * The frame of every settings page, one's own, a project's and the administration: a heading that
	 * says whom the page applies to, the sections at the side (a select where there is no room), and
	 * the open section. Which one is open stands in the address (`#labels`, see `sectionOf`).
	 */
	import { Check } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { PageHeader, Select } from '$lib/components/ui';
	import { t } from './messages';

	interface Props {
		title: string;
		/** Whom these settings apply to: "Only for you, …". */
		scope: string;
		scopeIcon: IconComponent;
		sections: readonly SettingsNavItem<T>[];
		section: T;
		/** Goes up with every change that was saved at once: says "Saved" for a moment. */
		saves?: number;
		/** The bar above names the page already (the phone's): only screen readers get the title. */
		named?: boolean;
		children: Snippet;
	}
	let {
		title,
		scope,
		scopeIcon: ScopeIcon,
		sections,
		section,
		saves = 0,
		named = false,
		children
	}: Props = $props();

	let root = $state<HTMLElement | null>(null);

	let saved = $state(false);
	// svelte-ignore state_referenced_locally
	const before = saves;
	$effect(() => {
		if (saves <= before) return;
		saved = true;
		const timer = setTimeout(() => (saved = false), 2500);
		return () => clearTimeout(timer);
	});

	// Another section begins at its top.
	let shown: T | undefined;
	$effect(() => {
		const now = section;
		if (shown !== undefined && shown !== now) root?.closest('main')?.scrollTo({ top: 0 });
		shown = now;
	});

	const open = (id: T) =>
		void goto(`${page.url.pathname}${page.url.search}#${id}`, { reset: false, replace: true });
</script>

<div bind:this={root} class="@container mx-auto w-full max-w-5xl pb-16">
	<div class={named ? 'px-4 pt-4 sm:px-6' : 'z-20 bg-canvas @[52rem]:sticky @[52rem]:top-0'}>
		{#if named}<h1 class="sr-only">{title}</h1>{:else}<PageHeader {title} class="!pb-0" />{/if}
		<p
			class="flex items-start gap-2 text-sm text-muted {named
				? ''
				: 'px-4 pt-0.5 pb-4 sm:px-6 lg:px-8'}"
			data-testid="settings-scope"
		>
			<ScopeIcon size={15} strokeWidth={1.9} class="mt-[0.1875rem] shrink-0" aria-hidden="true" />
			<span class="min-w-0">{scope}</span>
		</p>
	</div>

	<div
		class="px-4 sm:px-6 lg:px-8 @[52rem]:grid @[52rem]:grid-cols-[12rem_minmax(0,1fr)] @[52rem]:gap-10"
	>
		<nav aria-label={t('sections')} class="hidden @[52rem]:block">
			<ul class="sticky top-24 -ml-2 flex flex-col gap-0.5">
				{#each sections as s (s.id)}
					{const here = $derived(s.id === section)}
					<li>
						<a
							href="{page.url.pathname}{page.url.search}#{s.id}"
							data-sveltekit-replacestate
							data-sveltekit-reset="false"
							aria-current={here ? 'true' : undefined}
							class="flex min-h-8 items-center gap-2.5 rounded-lg px-2 py-1.5 text-sm transition-colors touch:min-h-11 {here
								? 'bg-accent-soft font-semibold text-fg'
								: 'font-medium text-muted hover:bg-hover hover:text-fg'}"
						>
							<s.icon
								size={16}
								strokeWidth={here ? 2.1 : 1.8}
								class="shrink-0 {here ? 'text-accent-text' : ''}"
								aria-hidden="true"
							/>
							<span class="min-w-0 flex-1 leading-5">{s.label}</span>
							{#if s.count !== undefined}
								<span class="text-xs font-normal text-subtle tabular">{s.count}</span>
							{/if}
						</a>
					</li>
				{/each}
			</ul>
		</nav>
		<div class="{named ? 'pt-3' : ''} pb-5 @[52rem]:hidden">
			<Select
				size="lg"
				aria-label={t('sections')}
				value={section}
				items={sections.map((s) => ({ value: s.id, label: s.label, icon: s.icon }))}
				onchange={open}
			/>
		</div>
		<div class="flex min-w-0 flex-col gap-10 @[52rem]:pt-2" data-section={section}>
			{@render children()}
		</div>
	</div>

	<div
		role="status"
		class="pointer-events-none fixed inset-x-0 z-30 flex justify-center {named
			? 'bottom-[calc(var(--safe-bottom)+4.25rem)] lying:bottom-[calc(var(--safe-bottom)+1rem)]'
			: 'bottom-5'}"
	>
		{#if saved}
			<span
				class="inline-flex animate-fade-in items-center gap-1.5 rounded-full border border-line bg-raised px-3 py-1 text-[0.8125rem] font-medium text-success-text shadow-md"
			>
				<Check size={14} strokeWidth={2.5} aria-hidden="true" />{t('saved')}
			</span>
		{/if}
	</div>
</div>
