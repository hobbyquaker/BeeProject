<script lang="ts">
	/** All / mine / unassigned, and a menu for the tasks of one other member. */
	import { ChevronDown } from '@lucide/svelte';
	import { Avatar, Button, Menu, MenuItem, SegmentedControl } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import type { TodoFilter } from './logic';
	import { t } from './messages';

	let { value, onchange }: { value: TodoFilter; onchange: (value: TodoFilter) => void } = $props();

	const others = $derived(currentProject.users.filter((u) => !session.isMe(u.id)));
	const person = $derived(currentProject.users.find((u) => u.id === value));
	const options = $derived([
		{ value: 'all', label: t('todo.filter.all') },
		{ value: 'me', label: t('todo.filter.me') },
		{ value: 'unassigned', label: t('todo.filter.unassigned') }
	]);
</script>

<!-- Alone in a project there is nothing to choose. -->
{#if others.length > 0 || value !== 'all'}
	<div class="flex flex-wrap items-center gap-2">
		<SegmentedControl
			value={typeof value === 'number' ? '' : value}
			{options}
			label={t('todo.filter')}
			onchange={(v) => onchange(v as TodoFilter)}
		/>
		{#if others.length > 0}
			<Menu>
				{#snippet trigger(props)}
					<Button
						{...props}
						variant={person ? 'secondary' : 'ghost'}
						iconRight={ChevronDown}
						aria-label={person
							? `${t('todo.filter.personLabel')}: ${person.name}`
							: t('todo.filter.personLabel')}
					>
						{#if person}<Avatar user={person} size="xs" />{/if}
						{person?.name ?? t('todo.filter.person')}
					</Button>
				{/snippet}
				{#each others as u (u.id)}
					<MenuItem onselect={() => onchange(u.id)}>
						<span class="flex items-center gap-2.5"><Avatar user={u} />{u.name}</span>
					</MenuItem>
				{/each}
			</Menu>
		{/if}
	</div>
{/if}
