<script lang="ts">
	/** Why a task stands where it stands, as one readable line; named tasks are links. */
	import { Lock } from '@lucide/svelte';
	import { isRestricted, type TodoNext } from '$lib/api';
	import { Tooltip } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { reasonsFor } from './logic';
	import { titleOf } from '$lib/features/task/title';
	import { reasonText, t } from './messages';

	interface Props {
		entry: TodoNext;
		/** Name the other task's title too, and say something even without a reason. */
		full?: boolean;
		class?: string;
	}
	let { entry, full = false, class: className = '' }: Props = $props();

	const parts = $derived(
		reasonsFor(entry)
			// The status, and in rows the date too, stand next to it; no need to say them twice.
			.filter((r) => r.kind !== 'started' && (full || r.kind !== 'due'))
			.map((r) => {
				const { text, link } = reasonText(r, currentProject.status(entry.task.status_id)?.name);
				const [before, after = ''] = link ? text.split('{ref}') : [text];
				return { kind: r.kind, before, after, link };
			})
	);
</script>

{#if parts.length > 0 || full}
	<p class="text-pretty {className}">
		{#each parts as p, i (p.kind)}
			{#if i > 0}<span class="mx-1.5 text-subtle" aria-hidden="true">·</span>{/if}<span
				class={i === 0 ? '' : 'text-muted'}
			>
				{i > 0 ? p.before : p.before.charAt(0).toUpperCase() + p.before.slice(1)}{#if p.link}
					{#if isRestricted(p.link)}
						<Tooltip text={core('task.restricted')}>
							<span class="inline-flex items-center gap-1 font-medium whitespace-nowrap">
								<Lock size={11} aria-hidden="true" />{p.link.ref}
							</span>
						</Tooltip>
					{:else}
						<Tooltip text={titleOf(p.link)} disabled={full}>
							<a
								href={taskPanel.href(p.link.ref)}
								class="relative z-10 rounded-xs font-medium underline decoration-current/30 underline-offset-2 hover:decoration-current"
							>
								{p.link.ref}<span class={full ? '' : 'max-sm:sr-only'}>
									{t('reason.title', { title: titleOf(p.link) })}
								</span>
							</a>
						</Tooltip>
					{/if}
				{/if}{p.after}
			</span>
		{:else}
			<span class="text-muted">{t('reason.none')}</span>
		{/each}
	</p>
{/if}
