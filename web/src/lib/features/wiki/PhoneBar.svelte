<script lang="ts">
	/** The top of the screen while one is in the wiki on a phone: where one is, the pages, the search. */
	import { BookOpen, ListTree, Search } from '@lucide/svelte';
	import { Button, IconButton } from '$lib/components/ui';
	import { t } from './messages';
	import { SEARCH_HREF } from './text';
	import { wiki } from './wiki.svelte';
</script>

<div class="bee-top flex h-14 items-center gap-1 pr-3 pl-2 lying:h-8 lying:pr-0 lying:pl-1">
	<a
		href="/wiki"
		class="flex h-12 min-w-0 items-center gap-2.5 rounded-lg px-2 transition-colors active:bg-hover lying:h-8 lying:gap-2"
	>
		<span
			class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent-text lying:size-6 lying:rounded-md"
			aria-hidden="true"
		>
			<BookOpen class="size-4.5 lying:size-3.5" strokeWidth={2} />
		</span>
		<span class="truncate text-base font-semibold tracking-tight text-fg lying:text-sm">
			{t('wiki.title')}
		</span>
	</a>
	<span class="flex-1"></span>
	<Button
		variant="ghost"
		icon={ListTree}
		class="lying:h-8"
		aria-haspopup="dialog"
		aria-expanded={wiki.navOpen}
		onclick={() => (wiki.navOpen = true)}
	>
		{t('nav.all')}
	</Button>
	<IconButton
		icon={Search}
		label={t('search.label')}
		tooltip={false}
		href={SEARCH_HREF}
		class="lying:h-8 lying:w-11"
	/>
</div>
