<script lang="ts">
	/** Ticks that waited for a connection and then did not count: they stay until somebody has seen them. */
	import { CircleAlert } from '@lucide/svelte';
	import type { Id } from '$lib/api';
	import { Button } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { t } from './messages';
	import { ticks } from './ticks.svelte';

	let { projectId, class: className = '' }: { projectId: Id; class?: string } = $props();
	const problems = $derived(ticks.problems.filter((p) => p.projectId === projectId));
</script>

{#if problems.length > 0}
	<div
		class="flex items-start gap-3 rounded-xl bg-warning-soft px-4 py-3 text-warning-text {className}"
		role="alert"
	>
		<CircleAlert size={18} class="mt-0.5 shrink-0" aria-hidden="true" />
		<div class="min-w-0 flex-1 text-sm leading-snug">
			<p class="font-semibold">{t('sync.problems')}</p>
			<ul class="mt-1 flex flex-col gap-1 [overflow-wrap:anywhere]">
				{#each problems as p (p.id)}<li>{t(`sync.${p.reason}`, { name: p.name })}</li>{/each}
			</ul>
		</div>
		<Button size="sm" class="shrink-0" onclick={() => ticks.dismiss(projectId)}>
			{core('common.dismiss')}
		</Button>
	</div>
{/if}
