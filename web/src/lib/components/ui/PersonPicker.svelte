<script lang="ts">
	/**
	 * Choosing who does something, from a menu: several people, each with a tick, or with
	 * `multiple={false}` one of them. "Nobody" clears the choice.
	 *
	 *   <PersonPicker {people} value={task.assignees} onchange={save}>
	 *     {#snippet trigger(props)}<button {...props}>…</button>{/snippet}
	 *   </PersonPicker>
	 */
	import { UserRound } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import type { User } from '$lib/api';
	import { t } from '$lib/i18n/index.svelte';
	import Avatar from './Avatar.svelte';
	import Menu from './Menu.svelte';
	import MenuCheckItem from './MenuCheckItem.svelte';
	import MenuItem from './MenuItem.svelte';
	import MenuRadioGroup from './MenuRadioGroup.svelte';
	import MenuSeparator from './MenuSeparator.svelte';

	interface Props {
		/** Who can be chosen, in the order of the list. */
		people: readonly User[];
		value: readonly User[];
		multiple?: boolean;
		/** What to call a person in the list ("Maja (me)"); their name if absent. */
		label?: (user: User) => string;
		open?: boolean;
		trigger: Snippet<[Record<string, unknown>]>;
		onchange: (users: User[]) => void;
	}
	let {
		people,
		value,
		multiple = true,
		label = (u) => u.name,
		open = $bindable(false),
		trigger,
		onchange
	}: Props = $props();

	const NOBODY = 'nobody';
	const has = (user: User) => value.some((u) => u.id === user.id);
	/** Somebody who left the project is on the task until they are taken off. */
	const rows = $derived([...people, ...value.filter((v) => !people.some((p) => p.id === v.id))]);

	function toggle(user: User, on: boolean) {
		const rest = value.filter((u) => u.id !== user.id);
		onchange(on ? [...rest, user] : rest);
	}
	function pick(id: string) {
		const user = rows.find((p) => String(p.id) === id);
		onchange(user ? [user] : []);
	}
</script>

<Menu bind:open {trigger}>
	{#if multiple}
		{#each rows as user (user.id)}
			<MenuCheckItem bind:checked={() => has(user), (on) => toggle(user, on)}>
				<span class="flex min-w-0 items-center gap-2.5">
					<Avatar {user} size="xs" />
					<span class="truncate">{label(user)}</span>
				</span>
			</MenuCheckItem>
		{/each}
		<MenuSeparator />
		<MenuItem icon={UserRound} disabled={value.length === 0} onselect={() => onchange([])}>
			{t('common.unassigned')}
		</MenuItem>
	{:else}
		<MenuRadioGroup
			value={value.length > 1 ? '' : String(value[0]?.id ?? NOBODY)}
			options={[
				...rows.map((p) => ({ value: String(p.id), label: label(p) })),
				{ value: NOBODY, label: t('common.unassigned') }
			]}
			closeOnSelect
			onchange={pick}
		>
			{#snippet item(opt)}
				<Avatar user={rows.find((p) => String(p.id) === opt.value) ?? null} size="xs" />
				<span class="truncate">{opt.label}</span>
			{/snippet}
		</MenuRadioGroup>
	{/if}
</Menu>
