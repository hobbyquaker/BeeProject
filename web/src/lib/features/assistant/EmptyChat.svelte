<script lang="ts">
	/** A conversation before the first question: what it can do, what it may do, ideas to start with. */
	import { assistant } from './assistant.svelte';
	import { where } from './context';
	import { t } from './messages';
	import { suggestions } from './suggestions';

	let { onpick }: { onpick: (text: string) => void } = $props();

	const access = $derived(assistant.status?.write_access ?? 'off');
	const chips = $derived(suggestions(where(assistant.status?.wiki_access ?? false), access));
</script>

<div class="my-auto flex flex-col items-center py-6 text-center">
	<img src="/brand/logo.svg" alt="" class="mb-3 size-16 select-none" draggable="false" />
	<h2 class="text-base font-semibold text-fg">{t('empty.title')}</h2>
	<p class="mt-1.5 max-w-sm text-sm text-pretty text-muted">
		{t('empty.text')}
		{t(`empty.${access}`)}
	</p>
	<ul class="mt-5 flex max-w-md flex-wrap justify-center gap-2">
		{#each chips as chip (chip)}
			<li class="max-w-full">
				<button
					type="button"
					class="rounded-2xl border border-line-strong bg-surface px-3 py-1.5 text-[0.8125rem] text-fg shadow-xs transition-colors hover:border-accent hover:bg-accent-soft touch:min-h-11 touch:px-4"
					onclick={() => onpick(chip)}
				>
					{chip.trim()}{chip.endsWith(' ') ? ' …' : ''}
				</button>
			</li>
		{/each}
	</ul>
	<p class="mt-6 text-xs text-pretty text-subtle">
		<a href="/settings#assistant" class="underline underline-offset-2 hover:text-muted">
			{t('empty.privacy')}
		</a>
	</p>
</div>
