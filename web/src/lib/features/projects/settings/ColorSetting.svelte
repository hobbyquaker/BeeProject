<script lang="ts">
	/** The project's colour, from the palette. Applies at once, like the rule for assignees. */
	import { Check } from '@lucide/svelte';
	import { RadioGroup as R } from 'bits-ui';
	import { api, type ProjectDetail } from '$lib/api';
	import { Card, ProjectTile, toast } from '$lib/components/ui';
	import { projects } from '$lib/stores/projects.svelte';
	import {
		colorName,
		PROJECT_COLORS,
		projectColor,
		type ProjectColor
	} from '$lib/utils/projectColor';
	import { t } from '../messages';

	let { project, onsaved }: { project: ProjectDetail; onsaved?: () => void } = $props();

	const isOwner = $derived(project.role === 'owner');
	/** What was just chosen, until the server has answered. */
	let chosen = $state<ProjectColor | null>(null);
	const color = $derived(chosen ?? projectColor(project));
	/** The person's other projects in this colour. */
	const others = $derived(
		projects.list.filter((p) => p.id !== project.id && projectColor(p) === color)
	);

	let turn = 0;
	async function save(next: ProjectColor) {
		const mine = ++turn;
		chosen = next;
		try {
			const p = await api.projects.update(project.id, { color: next });
			if (mine !== turn) return; // chosen again meanwhile
			projects.upsert(p);
			onsaved?.();
		} catch (e) {
			if (mine === turn) toast.error(e);
		} finally {
			if (mine === turn) chosen = null;
		}
	}
</script>

<Card class="flex items-start gap-4">
	<ProjectTile project={{ ...project, color }} size="lg" />
	<div class="min-w-0 flex-1">
		<R.Root
			value={color}
			onValueChange={(v) => void save(v as ProjectColor)}
			disabled={!isOwner}
			orientation="horizontal"
			aria-label={t('color.title')}
			class="flex flex-wrap gap-2"
		>
			{#each PROJECT_COLORS as c (c)}
				<R.Item
					value={c}
					aria-label={colorName(c)}
					title={colorName(c)}
					data-project-color={c}
					class="flex size-8 items-center justify-center rounded-full bg-project-fill text-project-ink ring-1 ring-project/50 transition-transform ring-inset enabled:hover:scale-110 disabled:cursor-default data-[state=checked]:ring-2 data-[state=checked]:ring-project disabled:data-[state=unchecked]:opacity-45 touch:size-11"
				>
					{#if c === color}<Check size={16} strokeWidth={2.75} aria-hidden="true" />{/if}
				</R.Item>
			{/each}
		</R.Root>
		<p class="mt-2.5 text-[0.8125rem] leading-5 text-pretty text-muted" role="status">
			{others.length
				? t('color.shared', {
						color: colorName(color),
						names: others.map((p) => p.name).join(', ')
					})
				: colorName(color)}
		</p>
	</div>
</Card>
