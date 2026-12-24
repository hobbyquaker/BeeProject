<script lang="ts">
	/**
	 * Quick capture: a title and Enter. Everything else has a sensible default. Opened by
	 * `newTask.open()` (`C`, the palette); mounted by the palette.
	 */
	import { ChevronsUpDown } from '@lucide/svelte';
	import { tick, untrack } from 'svelte';
	import { api, type Priority, type ProjectDetail, type TaskCreate, type User } from '$lib/api';
	import {
		Assignees,
		Avatar,
		Button,
		Dialog,
		Field,
		FormActions,
		Input,
		Kbd,
		PersonPicker,
		PriorityIcon,
		ProjectTile,
		Select,
		StatusDot,
		toast
	} from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { peopleText } from '$lib/utils/assignees';
	import { t } from './messages';
	import { newTask } from './new-task.svelte';
	import { openTask } from './open-task';

	const PRIORITIES: Priority[] = ['urgent', 'high', 'medium', 'low'];

	const uid = $props.id();
	let field = $state<HTMLInputElement | null>(null);
	let statusId = $state<number | null>(null);
	let priority = $state<Priority>('medium');
	let assignees = $state.raw<User[]>([]);
	let saving = $state(false);

	// ── the chosen project's columns and people ──
	let other = $state.raw<ProjectDetail | null>(null);
	const detail = $derived.by(() => {
		if (currentProject.id === newTask.projectId) return currentProject.project;
		return other?.id === newTask.projectId ? other : null;
	});
	$effect(() => {
		const id = newTask.projectId;
		if (!newTask.isOpen || id === null || currentProject.id === id) return;
		if (untrack(() => other?.id) !== id) other = null;
		let alive = true;
		api.projects
			.get(id)
			.then((p) => {
				if (alive) other = { ...p, statuses: p.statuses.sort((a, b) => a.position - b.position) };
			})
			.catch((e) => {
				if (alive) toast.error(e);
			});
		return () => (alive = false);
	});

	const statuses = $derived(detail?.statuses ?? []);
	const people = $derived((detail?.members ?? []).map((m) => m.user));
	// A choice made for another project falls back to the default.
	const status = $derived(statuses.find((s) => s.id === statusId) ?? statuses[0]);
	const multiple = $derived(detail?.multiple_assignees ?? true);
	const chosen = $derived(
		assignees.filter((u) => people.some((p) => p.id === u.id)).slice(0, multiple ? undefined : 1)
	);
	const title = $derived(newTask.title.trim());

	$effect(() => {
		if (!newTask.isOpen) return;
		statusId = null;
		priority = 'medium';
		assignees = [];
		void tick().then(() => field?.select());
	});

	async function create(open: boolean) {
		const projectId = newTask.projectId;
		if (!title || saving || projectId === null) return;
		saving = true;
		// Not chosen, not sent: the server puts it into the first column.
		const data: TaskCreate = { title, priority };
		if (status) data.status_id = status.id;
		if (chosen.length) data.assignee_ids = chosen.map((u) => u.id);
		try {
			const task = await api.tasks.create(projectId, data);
			tasks.setDetail(task);
			newTask.isOpen = false;
			newTask.title = '';
			if (open) await openTask(task.ref);
			else
				toast.success(t('new.created', { ref: task.ref }), {
					description: task.title,
					action: { label: t('new.show'), run: () => void openTask(task.ref) }
				});
		} catch (e) {
			toast.error(e);
		} finally {
			saving = false;
		}
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing || e.key !== 'Enter' || !(e.ctrlKey || e.metaKey)) return;
		e.preventDefault();
		e.stopPropagation();
		if (!e.repeat) void create(true);
	}
</script>

<Dialog bind:open={newTask.isOpen} title={t('new.title')} dismissible={!saving}>
	<form
		id="new-task"
		class="flex flex-col gap-5"
		onkeydowncapture={onkeydown}
		onsubmit={(e) => {
			e.preventDefault();
			void create(false);
		}}
	>
		<Input
			bind:value={newTask.title}
			bind:ref={field}
			size="lg"
			aria-label={t('new.what')}
			placeholder={t('new.placeholder')}
			autofocus
			required
			maxlength={300}
			autocomplete="off"
			enterkeyhint="done"
		/>
		<div class="grid grid-cols-2 gap-x-3 gap-y-4">
			<Select
				label={t('new.project')}
				bind:value={newTask.projectId}
				items={newTask.projects.map((p) => ({ value: p.id, label: p.name }))}
			>
				{#snippet item(it)}
					{const p = $derived(projects.byId(it.value))}
					{#if p}<ProjectTile project={p} size="sm" class="-ml-1 scale-90" />{/if}
					<span class="truncate">{it.label}</span>
				{/snippet}
			</Select>
			<Select
				label={t('new.status')}
				value={status?.id ?? null}
				onchange={(v) => (statusId = v)}
				disabled={!detail}
				items={statuses.map((s) => ({ value: s.id, label: s.name }))}
			>
				{#snippet item(it)}
					{const s = $derived(statuses.find((x) => x.id === it.value))}
					{#if s}<StatusDot category={s.category} color={s.color} label="" />{/if}
					<span class="truncate">{it.label}</span>
				{/snippet}
			</Select>
			<Select
				label={core('priority.label')}
				bind:value={priority}
				items={PRIORITIES.map((p) => ({ value: p, label: core(`priority.${p}`) }))}
			>
				{#snippet item(it)}<PriorityIcon priority={it.value} label />{/snippet}
			</Select>
			<Field for="{uid}-who" label={t('new.assignee')}>
				<PersonPicker {people} value={chosen} {multiple} onchange={(users) => (assignees = users)}>
					{#snippet trigger(props)}
						<button
							{...props}
							id="{uid}-who"
							type="button"
							class="bee-control flex h-9 items-center justify-between gap-2 pr-2.5 pl-3 text-left text-sm touch:h-11"
							disabled={!detail}
						>
							<span class="flex min-w-0 items-center gap-2">
								{#if chosen.length}
									<Assignees users={chosen} size="xs" />
									<span class="truncate">{peopleText(chosen)}</span>
								{:else}
									<Avatar user={null} size="xs" />
									<span class="truncate">{t('new.nobody')}</span>
								{/if}
							</span>
							<ChevronsUpDown size={14} class="shrink-0 text-subtle" aria-hidden="true" />
						</button>
					{/snippet}
				</PersonPicker>
			</Field>
		</div>
	</form>
	{#snippet footer()}
		<FormActions
			form="new-task"
			submit={t('new.submit')}
			disabled={!title}
			busy={saving}
			oncancel={() => (newTask.isOpen = false)}
		>
			<Button variant="ghost" onclick={() => void create(true)} disabled={!title || saving}>
				{t('new.submitOpen')}
				<Kbd keys="Mod ↵" class="touch:hidden" />
			</Button>
		</FormActions>
	{/snippet}
</Dialog>
