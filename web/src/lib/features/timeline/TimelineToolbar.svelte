<script lang="ts">
	/** The timeline's controls: search, the board's filters, grouping, done tasks, zoom, today. */
	import { CalendarCheck, Info, ListFilter, Rows3, Search, X } from '@lucide/svelte';
	import type { Label, User } from '$lib/api';
	import {
		Avatar,
		Button,
		CountBadge,
		IconButton,
		Input,
		LabelChip,
		Menu,
		MenuCheckItem,
		MenuItem,
		MenuLabel,
		MenuRadioGroup,
		MenuSeparator,
		Popover,
		PriorityIcon,
		SegmentedControl,
		Switch,
		Toolbar
	} from '$lib/components/ui';
	import { t } from '$lib/i18n/index.svelte';
	import { tt } from './messages';
	import TimelineLegend from './TimelineLegend.svelte';
	import {
		filterCount,
		type GroupBy,
		PRIORITIES,
		SORTS,
		ZOOMS,
		type ViewState,
		type Zoom
	} from './model';

	interface Props {
		view: ViewState;
		/** The zoom in effect (the view's may be `auto`). */
		zoom: Zoom;
		/** The legend sits in the footer on wide screens and behind a button on narrow ones. */
		compact: boolean;
		hasTarget: boolean;
		/** The ways to group. */
		groups: readonly GroupBy[];
		users: readonly User[];
		/** Each with the ids it stands for (several projects have labels of the same name). */
		labels: readonly { label: Label; ids: readonly number[] }[];
		onchange: (part: Partial<ViewState>) => void;
		ontoday: () => void;
	}
	let { view, zoom, compact, hasTarget, groups, users, labels, onchange, ontoday }: Props =
		$props();

	const count = $derived(filterCount(view));

	function toggle<T>(list: readonly T[], value: T, on: boolean): T[] {
		return on ? [...list.filter((v) => v !== value), value] : list.filter((v) => v !== value);
	}
</script>

<Toolbar label={tt('tl.search')} class="phone:gap-x-1.5">
	<Input
		type="search"
		icon={Search}
		value={view.q}
		oninput={(e) => onchange({ q: e.currentTarget.value })}
		placeholder={tt('tl.search')}
		aria-label={tt('tl.search')}
		class="w-52 phone:w-auto phone:min-w-0 phone:flex-1 lying:w-auto lying:max-w-64 lying:min-w-20 lying:flex-1"
	/>

	<Menu class="w-60">
		{#snippet trigger(props)}
			<Button
				{...props}
				icon={ListFilter}
				aria-label={tt('tl.filter')}
				class={compact ? '!px-3 lying:!px-2.5' : ''}
			>
				{#if !compact}{tt('tl.filter')}{/if}
				<CountBadge {count} class="-mr-0.5" />
			</Button>
		{/snippet}
		<MenuCheckItem checked={view.mine} onchange={(v) => onchange({ mine: v })}>
			{tt('tl.filter.mine')}
		</MenuCheckItem>
		<MenuCheckItem checked={view.blocked} onchange={(v) => onchange({ blocked: v })}>
			{tt('tl.filter.blocked')}
		</MenuCheckItem>
		{#if compact}
			<MenuCheckItem checked={view.showDone} onchange={(v) => onchange({ showDone: v })}>
				{tt('tl.showDone')}
			</MenuCheckItem>
		{/if}
		<MenuLabel>{tt('tl.filter.assignee')}</MenuLabel>
		{#each users as user (user.id)}
			<MenuCheckItem
				checked={view.assignees.includes(user.id)}
				onchange={(v) => onchange({ assignees: toggle(view.assignees, user.id, v) })}
			>
				<span class="flex items-center gap-2">
					<Avatar {user} size="xs" />
					<span class="truncate">{user.name}</span>
				</span>
			</MenuCheckItem>
		{/each}
		<MenuCheckItem
			checked={view.assignees.includes('none')}
			onchange={(v) => onchange({ assignees: toggle(view.assignees, 'none', v) })}
		>
			<span class="flex items-center gap-2">
				<Avatar user={null} size="xs" />
				{t('common.unassigned')}
			</span>
		</MenuCheckItem>
		<MenuLabel>{t('priority.label')}</MenuLabel>
		{#each PRIORITIES as priority (priority)}
			<MenuCheckItem
				checked={view.priorities.includes(priority)}
				onchange={(v) => onchange({ priorities: toggle(view.priorities, priority, v) })}
			>
				<PriorityIcon {priority} label />
			</MenuCheckItem>
		{/each}
		{#if labels.length > 0}
			<MenuLabel>{tt('tl.filter.labels')}</MenuLabel>
			{#each labels as { label, ids } (label.id)}
				<MenuCheckItem
					checked={ids.some((id) => view.labels.includes(id))}
					onchange={(v) =>
						onchange({
							labels: ids.reduce((list, id) => toggle(list, id, v), view.labels)
						})}
				>
					<LabelChip {label} size="sm" />
				</MenuCheckItem>
			{/each}
		{/if}
		{#if count > 0}
			<MenuSeparator />
			<MenuItem
				icon={X}
				onselect={() =>
					onchange({ mine: false, blocked: false, assignees: [], priorities: [], labels: [] })}
			>
				{tt('tl.filter.clear')}
			</MenuItem>
		{/if}
	</Menu>

	<Menu>
		{#snippet trigger(props)}
			<Button
				{...props}
				icon={Rows3}
				aria-label={tt('tl.group')}
				class={compact ? '!px-3 lying:!px-2.5' : ''}
			>
				{#if !compact}
					{view.group === groups[0] ? tt('tl.group') : tt(`tl.group.${view.group}`)}
				{/if}
			</Button>
		{/snippet}
		<MenuRadioGroup
			value={view.group}
			label={tt('tl.group')}
			options={groups.map((g) => ({ value: g, label: tt(`tl.group.${g}`) }))}
			onchange={(group) => onchange({ group })}
		/>
		<MenuSeparator />
		<MenuRadioGroup
			value={view.sort}
			label={tt('tl.sort')}
			options={SORTS.map((s) => ({ value: s, label: tt(`tl.sort.${s}`) }))}
			onchange={(sort) => onchange({ sort })}
		/>
	</Menu>

	{#if !compact}
		<Switch
			checked={view.showDone}
			label={tt('tl.showDone')}
			onchange={(showDone) => onchange({ showDone })}
			class="mx-1.5 !items-center"
		/>
	{/if}

	{#snippet end()}
		<SegmentedControl
			value={zoom}
			label={tt('tl.zoom')}
			options={ZOOMS.map((z) => ({ value: z, label: tt(`tl.zoom.${z}`) }))}
			onchange={(zoom) => onchange({ zoom })}
			class="max-[380px]:[&>*]:px-2!"
		/>
		<!-- Upright on a phone the row is full: there "today" is its icon, so that the legend's button fits. -->
		<div class="flex items-center gap-1">
			<Button icon={CalendarCheck} onclick={ontoday} aria-label={tt('tl.goToday')}>
				<span class="max-[430px]:hidden lying:max-md:hidden">{tt('tl.today')}</span>
			</Button>
			{#if compact}
				<Popover align="end" label={tt('tl.legend')} class="p-3.5">
					{#snippet trigger(props)}
						<IconButton {...props} icon={Info} label={tt('tl.legend')} />
					{/snippet}
					<TimelineLegend target={hasTarget} class="!flex-col !items-start !gap-2.5" />
				</Popover>
			{/if}
		</div>
	{/snippet}
</Toolbar>
