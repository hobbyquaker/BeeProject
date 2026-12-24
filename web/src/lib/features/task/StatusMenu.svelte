<script lang="ts">
	/** The statuses of the project to choose from: for the task in the panel and for its subtasks. */
	import type { Snippet } from 'svelte';
	import type { Id, Status } from '$lib/api';
	import { Menu, MenuRadioGroup, StatusDot } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';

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

	function choose(id: string) {
		const status = currentProject.status(Number(id));
		if (status && status.id !== value) onchange(status);
	}
</script>

<Menu bind:open {align} {trigger}>
	<MenuRadioGroup
		value={String(value)}
		options={currentProject.statuses.map((s) => ({ value: String(s.id), label: s.name }))}
		closeOnSelect
		onchange={choose}
	>
		{#snippet item(opt)}
			{const s = $derived(currentProject.status(Number(opt.value)))}
			{#if s}<StatusDot category={s.category} color={s.color} label="" />{/if}
			<span class="truncate">{opt.label}</span>
		{/snippet}
	</MenuRadioGroup>
</Menu>
