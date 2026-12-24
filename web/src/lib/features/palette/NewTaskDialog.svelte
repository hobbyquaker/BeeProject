<script lang="ts">
	/**
	 * Quick capture: a title and Enter. Everything else has a sensible default. Opened by
	 * `newTask.open()` (`C`, the palette); mounted by the palette.
	 */
	import { tick, untrack } from 'svelte';
	import { api, type Priority, type ProjectDetail, type TaskCreate } from '$lib/api';
	import {
		Avatar,
		Button,
		Dialog,
		FormActions,
		Input,
		Kbd,
		PriorityIcon,
		ProjectTile,
		Select,
		StatusDot,
		toast
	} from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from './messages';
	import { newTask } from './new-task.svelte';
	import { openTask } from './open-task';

	const PRIORITIES: Priority[] = ['urgent', 'high', 'medium', 'low'];
	const NOBODY = 0;

	let field = $state<HTMLInputElement | null>(null);
	let statusId = $state<number | null>(null);
	let priority = $state<Priority>('medium');
	let assigneeId = $state(NOBODY);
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
	const assignee = $derived(people.find((u) => u.id === assigneeId) ?? null);
	const title = $derived(newTask.title.trim());

	$effect(() => {
		if (!newTask.isOpen) return;
		statusId = null;
		priority = 'medium';
		assigneeId = NOBODY;
		void tick().then(() => field?.select());
	});

	async function create(open: boolean) {
		const projectId = newTask.projectId;
		if (!title || saving || projectId === null) return;
		saving = true;
		// Not chosen, not sent: the server puts it into the first column.
		const data: TaskCreate = { title, priority };
		if (status) data.status_id = status.id;
		if (assignee) data.assignee_id = assignee.id;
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
			<Select
				label={t('new.assignee')}
				value={assignee?.id ?? NOBODY}
				onchange={(v) => (assigneeId = v)}
				disabled={!detail}
				items={[
					{ value: NOBODY, label: t('new.nobody') },
					...people.map((u) => ({ value: u.id, label: u.name }))
				]}
			>
				{#snippet item(it)}
					<Avatar user={people.find((u) => u.id === it.value) ?? null} size="xs" />
					<span class="truncate">{it.label}</span>
				{/snippet}
			</Select>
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
