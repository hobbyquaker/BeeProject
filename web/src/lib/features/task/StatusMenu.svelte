<script lang="ts">
	/** The statuses of the task's project to choose from: for the task in the panel and for its subtasks. */
	import type { Snippet } from 'svelte';
	import type { Id, Status } from '$lib/api';
	import { Menu, MenuRadioGroup, StatusDot } from '$lib/components/ui';
	import { projectOf, statusOf } from '$lib/stores/allProjects.svelte';

	interface Props {
		value: Id;
		open?: boolean;
		align?: 'start' | 'end';
		/** Spread the props onto the element that opens the menu. */
		trigger: Snippet<[Record<string, unknown>]>;
		/** Only called for another status than the current one. */
		onchange: (status: Status) => void;
	}
	let { value, open = $bindable(false), align = 'start', trigger, onchange }: Props = $props();

	const statuses = $derived(projectOf(statusOf(value)?.project_id)?.statuses ?? []);

	function choose(id: string) {
		const status = statusOf(Number(id));
		if (status && status.id !== value) onchange(status);
	}
</script>

<Menu bind:open {align} {trigger}>
	<MenuRadioGroup
		value={String(value)}
		options={statuses.map((s) => ({ value: String(s.id), label: s.name }))}
		closeOnSelect
		onchange={choose}
	>
		{#snippet item(opt)}
			{const s = $derived(statusOf(Number(opt.value)))}
			{#if s}<StatusDot category={s.category} color={s.color} label="" />{/if}
			<span class="truncate">{opt.label}</span>
		{/snippet}
	</MenuRadioGroup>
</Menu>
