<script lang="ts">
	/**
	 * The filter bar above the board: text, people (their pictures toggle), "mine", "blocked",
	 * labels and priority. It only says what should change; the board keeps the state and the URL.
	 */
	import { ChevronDown, Hourglass, Search, Tag, UserRound, X } from '@lucide/svelte';
	import type { Label, User } from '$lib/api';
	import {
		Avatar,
		Button,
		FilterChip,
		Input,
		LabelChip,
		Menu,
		MenuCheckItem,
		MenuLabel,
		PriorityIcon,
		Toolbar,
		Tooltip
	} from '$lib/components/ui';
	import { activeCount, PRIORITIES, toggle, type BoardFilters } from './filters';
	import { m } from './messages';

	interface Props {
		filters: BoardFilters;
		users: readonly User[];
		/** Each with the ids it stands for: all projects at once have several labels of the same name. */
		labels: readonly { label: Label; ids: readonly number[] }[];
		/** Whether anyone has tasks without an assignee (else the "nobody" toggle is noise). */
		showNobody: boolean;
		/** The signed-in user: "mine" lights up their picture too. */
		meId: number | null;
		onchange: (next: BoardFilters, opts?: { typing?: boolean }) => void;
		onclear: () => void;
		input?: HTMLInputElement | null;
	}
	let {
		filters,
		users,
		labels,
		showNobody,
		meId,
		onchange,
		onclear,
		input = $bindable(null)
	}: Props = $props();

	const count = $derived(activeCount(filters));
	const anyPerson = $derived(filters.assignees.length > 0 || filters.mine);
	const isOn = (ids: readonly number[]) => ids.some((id) => filters.labels.includes(id));
	const chosenLabels = $derived(labels.filter((l) => isOn(l.ids)).length);
	const people = $derived<(User | null)[]>(showNobody ? [...users, null] : [...users]);
</script>

<Toolbar label={m('board.filter.search')}>
	<Input
		value={filters.q}
		bind:ref={input}
		oninput={(e) => onchange({ ...filters, q: e.currentTarget.value }, { typing: true })}
		onkeydown={(e) => {
			if (e.key === 'Escape' && filters.q) {
				e.stopPropagation();
				onchange({ ...filters, q: '' });
			}
		}}
		type="search"
		icon={Search}
		class="w-52 phone:w-full"
		inputClass="[&::-webkit-search-cancel-button]:hidden"
		aria-label={m('board.filter.search')}
		placeholder={m('board.filter.searchPlaceholder')}
		autocomplete="off"
	>
		{#snippet trailing()}
			{#if filters.q}
				<button
					type="button"
					aria-label={m('board.filter.clearSearch')}
					class="flex size-5 items-center justify-center rounded text-subtle hover:bg-hover hover:text-fg touch:size-8"
					onclick={() => {
						onchange({ ...filters, q: '' });
						input?.focus();
					}}
				>
					<X size={13} aria-hidden="true" />
				</button>
			{/if}
		{/snippet}
	</Input>

	<div
		class="flex min-w-0 items-center gap-2 phone:-mx-4 phone:-my-1 phone:w-screen phone:[scrollbar-width:none] phone:overflow-x-auto phone:px-4 phone:py-1"
	>
		{#if people.length > 0}
			<div
				class="flex shrink-0 items-center gap-0.5"
				role="group"
				aria-label={m('board.filter.people')}
			>
				{#each people as user (user?.id ?? 'none')}
					{const key = $derived(user?.id ?? ('none' as const))}
					{const on = $derived(filters.assignees.includes(key))}
					{const name = $derived(
						user ? m('board.filter.person', { name: user.name }) : m('board.filter.nobody')
					)}
					<Tooltip text={name} side="bottom">
						<button
							type="button"
							aria-pressed={on}
							aria-label={name}
							class="flex size-9 items-center justify-center rounded-full transition-[opacity,box-shadow,transform] duration-150 active:scale-95 touch:size-10 {on
								? 'ring-2 ring-accent ring-inset'
								: anyPerson && !(filters.mine && user?.id === meId)
									? 'opacity-45 hover:opacity-100'
									: 'hover:bg-hover'}"
							onclick={() => onchange({ ...filters, assignees: toggle(filters.assignees, key) })}
						>
							<Avatar {user} size="sm" />
						</button>
					</Tooltip>
				{/each}
			</div>
		{/if}

		<div class="flex flex-wrap items-center gap-1.5 phone:flex-nowrap">
			<Tooltip text={m('board.filter.mineHint')} side="bottom">
				<FilterChip
					active={filters.mine}
					icon={UserRound}
					onclick={() => onchange({ ...filters, mine: !filters.mine })}
				>
					{m('board.filter.mine')}
				</FilterChip>
			</Tooltip>
			<Tooltip text={m('board.filter.blockedHint')} side="bottom">
				<FilterChip
					active={filters.blocked}
					icon={Hourglass}
					onclick={() => onchange({ ...filters, blocked: !filters.blocked })}
				>
					{m('board.filter.blocked')}
				</FilterChip>
			</Tooltip>

			<Menu>
				{#snippet trigger(props)}
					<FilterChip
						{...props}
						toggle={false}
						active={chosenLabels > 0}
						count={chosenLabels}
						icon={Tag}
						iconRight={ChevronDown}
					>
						{m('board.filter.labels')}
					</FilterChip>
				{/snippet}
				{#if labels.length === 0}
					<MenuLabel>{m('board.filter.noLabels')}</MenuLabel>
				{/if}
				{#each labels as { label, ids } (label.id)}
					<MenuCheckItem
						checked={isOn(ids)}
						onchange={() => {
							const rest = filters.labels.filter((id) => !ids.includes(id));
							onchange({ ...filters, labels: isOn(ids) ? rest : [...rest, ...ids] });
						}}
					>
						<LabelChip {label} />
					</MenuCheckItem>
				{/each}
			</Menu>

			<Menu>
				{#snippet trigger(props)}
					<FilterChip
						{...props}
						toggle={false}
						active={filters.priorities.length > 0}
						count={filters.priorities.length}
						iconRight={ChevronDown}
					>
						{m('board.filter.priority')}
					</FilterChip>
				{/snippet}
				{#each PRIORITIES as p (p)}
					<MenuCheckItem
						checked={filters.priorities.includes(p)}
						onchange={() => onchange({ ...filters, priorities: toggle(filters.priorities, p) })}
					>
						<PriorityIcon priority={p} label />
					</MenuCheckItem>
				{/each}
			</Menu>

			{#if count > 0}
				<Button variant="ghost" icon={X} onclick={onclear}>
					{m('board.filter.clear')}
				</Button>
			{/if}
		</div>
	</div>
</Toolbar>
