<script lang="ts">
	/** What is always in view: status, priority, who, when, labels. */
	import type { Snippet } from 'svelte';
	import { PRIORITIES, type Priority, type Status, type Task } from '$lib/api';
	import {
		Avatar,
		Button,
		Menu,
		MenuRadioGroup,
		PriorityIcon,
		StatusDot,
		Tooltip
	} from '$lib/components/ui';
	import { formatDateTime, formatDay, t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import TaskDate from './TaskDate.svelte';
	import LabelsField from './LabelsField.svelte';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import StatusMenu from './StatusMenu.svelte';
	import { propButton } from './styles';

	let { task }: { task: Task } = $props();
	const panel = usePanel();

	const status = $derived(currentProject.status(task.status_id));
	const statusName = $derived(status?.name ?? core(`category.${task.status_category}`));

	/** The members, oneself first. */
	const people = $derived(
		[...currentProject.users].sort(
			(a, b) =>
				Number(session.isMe(b.id)) - Number(session.isMe(a.id)) || a.name.localeCompare(b.name)
		)
	);
	const isMember = $derived(!!session.user && !!currentProject.member(session.user.id));
	const NOBODY = 'nobody';

	const setStatus = (s: Status) => void panel.setStatus(task, s);
	function setPriority(priority: Priority) {
		if (priority !== task.priority) void panel.detail.update({ priority }, { priority });
	}
	function setAssignee(id: string) {
		const assignee = people.find((p) => String(p.id) === id) ?? null;
		if (assignee?.id !== task.assignee?.id)
			void panel.detail.update({ assignee_id: assignee?.id ?? null }, { assignee });
	}
</script>

{#snippet row(label: string, content: Snippet)}
	<div class="flex min-w-0 flex-col @lg/panel:flex-row @lg/panel:items-start">
		<dt
			class="shrink-0 text-xs text-muted @lg/panel:w-28 @lg/panel:py-1.5 @lg/panel:text-[0.8125rem] @lg/panel:leading-5 @4xl/panel:w-24 @lg/panel:touch:py-2.5"
		>
			{label}
		</dt>
		<dd class="min-w-0 flex-1">{@render content()}</dd>
	</div>
{/snippet}

{#snippet statusValue()}
	<StatusDot category={task.status_category} color={status?.color} label="" />
	<span class="truncate">{statusName}</span>
{/snippet}
{#snippet priorityValue()}
	<PriorityIcon priority={task.priority} size={15} label />
{/snippet}
{#snippet assigneeValue()}
	<Avatar user={task.assignee} size="xs" />
	<span class="truncate {task.assignee ? '' : 'text-subtle'}">
		{task.assignee?.name ?? core('common.unassigned')}
	</span>
{/snippet}

{#snippet statusField()}
	{#if panel.canEdit}
		<StatusMenu value={task.status_id} bind:open={panel.menus.status} onchange={setStatus}>
			{#snippet trigger(props)}
				<button
					{...props}
					type="button"
					class={propButton}
					aria-label="{t('prop.status')}: {statusName}"
				>
					{@render statusValue()}
				</button>
			{/snippet}
		</StatusMenu>
	{:else}
		<span class="flex h-8 items-center gap-2 text-sm">{@render statusValue()}</span>
	{/if}
{/snippet}

{#snippet priorityField()}
	{#if panel.canEdit}
		<Menu bind:open={panel.menus.priority}>
			{#snippet trigger(props)}
				<button
					{...props}
					type="button"
					class={propButton}
					aria-label="{core('priority.label')}: {core(`priority.${task.priority}`)}"
				>
					{@render priorityValue()}
				</button>
			{/snippet}
			<MenuRadioGroup
				value={task.priority}
				options={PRIORITIES.map((p) => ({ value: p, label: core(`priority.${p}`) }))}
				closeOnSelect
				onchange={setPriority}
			>
				{#snippet item(opt)}
					<PriorityIcon priority={opt.value} label />
				{/snippet}
			</MenuRadioGroup>
		</Menu>
	{:else}
		<span class="flex h-8 items-center gap-2 text-sm">{@render priorityValue()}</span>
	{/if}
{/snippet}

{#snippet assigneeField()}
	{#if panel.canEdit}
		<div class="flex items-center gap-3">
			<Menu bind:open={panel.menus.assignee}>
				{#snippet trigger(props)}
					<button
						{...props}
						type="button"
						class={propButton}
						aria-label="{t('prop.assignee')}: {task.assignee?.name ?? core('common.unassigned')}"
					>
						{@render assigneeValue()}
					</button>
				{/snippet}
				<MenuRadioGroup
					value={task.assignee ? String(task.assignee.id) : NOBODY}
					options={[
						...people.map((p) => ({
							value: String(p.id),
							label: session.isMe(p.id) ? t('prop.me', { name: p.name }) : p.name
						})),
						{ value: NOBODY, label: core('common.unassigned') }
					]}
					closeOnSelect
					onchange={setAssignee}
				>
					{#snippet item(opt)}
						<Avatar user={people.find((p) => String(p.id) === opt.value) ?? null} size="xs" />
						<span class="truncate">{opt.label}</span>
					{/snippet}
				</MenuRadioGroup>
			</Menu>
			{#if !task.assignee && isMember}
				<Button
					size="sm"
					variant="ghost"
					class="px-1.5! text-accent-text! @max-lg/panel:hidden"
					onclick={() => setAssignee(String(session.user?.id))}
				>
					{t('prop.assignMe')}
				</Button>
			{/if}
		</div>
	{:else}
		<span class="flex h-8 items-center gap-2 text-sm">{@render assigneeValue()}</span>
	{/if}
{/snippet}

{#snippet startField()}
	<TaskDate
		{task}
		field="planned_start_date"
		label={t('prop.start')}
		bind:open={panel.menus.start}
	/>
{/snippet}
{#snippet dueField()}
	<TaskDate {task} field="due_date" label={t('prop.due')} bind:open={panel.menus.due} />
{/snippet}
{#snippet labelsField()}
	<LabelsField {task} bind:open={panel.menus.labels} />
{/snippet}

{#snippet moment(value: string)}
	<span class="inline-flex h-8 items-center text-sm text-fg">
		<Tooltip text={formatDateTime(value)}><span>{formatDay(value)}</span></Tooltip>
	</span>
{/snippet}
{#snippet startedField()}{@render moment(task.started_at!)}{/snippet}
{#snippet completedField()}{@render moment(task.completed_at!)}{/snippet}

<!-- Column by column: how it stands on the left, when on the right; one column when there is room beside. -->
<dl
	class="grid auto-cols-[minmax(0,1fr)] grid-flow-col gap-x-6 gap-y-1.5 @lg/panel:gap-y-0.5 @4xl/panel:grid-flow-row @4xl/panel:grid-rows-none! {task.started_at
		? 'grid-rows-[repeat(4,auto)]'
		: 'grid-rows-[repeat(3,auto)]'}"
>
	{@render row(t('prop.status'), statusField)}
	{@render row(core('priority.label'), priorityField)}
	{@render row(t('prop.assignee'), assigneeField)}
	{#if task.started_at}{@render row(t('prop.started'), startedField)}{/if}
	{@render row(t('prop.start'), startField)}
	{@render row(t('prop.due'), dueField)}
	{@render row(t('prop.labels'), labelsField)}
	{#if task.completed_at}{@render row(t('prop.completed'), completedField)}{/if}
</dl>
