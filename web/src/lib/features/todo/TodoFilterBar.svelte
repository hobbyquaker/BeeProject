<script lang="ts">
	/** All / mine / unassigned, and a menu for the tasks of one other member. */
	import { ChevronDown } from '@lucide/svelte';
	import type { User } from '$lib/api';
	import { Avatar, Button, Menu, MenuItem, SegmentedControl } from '$lib/components/ui';
	import { session } from '$lib/stores/session.svelte';
	import type { TodoFilter } from './logic';
	import { t } from './messages';

	interface Props {
		value: TodoFilter;
		/** Everybody who may have a task here. */
		users: readonly User[];
		onchange: (value: TodoFilter) => void;
	}
	let { value, users, onchange }: Props = $props();

	const others = $derived(users.filter((u) => !session.isMe(u.id)));
	const person = $derived(users.find((u) => u.id === value));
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
