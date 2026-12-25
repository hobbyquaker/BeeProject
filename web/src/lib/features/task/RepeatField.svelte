<script lang="ts">
	/** How often a task comes back. A done one shows the task that followed it instead. */
	import { Repeat as RepeatIcon } from '@lucide/svelte';
	import { REPEATS, type Repeat, type Task } from '$lib/api';
	import { Menu, MenuRadioGroup, TaskRef, toast } from '$lib/components/ui';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import { nextDay, nextNote, repeatText } from './repeat';
	import { propButton } from './styles';

	let { task }: { task: Task } = $props();
	const panel = usePanel();

	const text = $derived(repeatText(task.repeat));
	const options = $derived(
		(['never', ...REPEATS] as const).map((value) => ({
			value,
			label: repeatText(value === 'never' ? null : value)
		}))
	);
	async function set(value: 'never' | Repeat) {
		const repeat = value === 'never' ? null : value;
		if (repeat === task.repeat) return;
		const { id } = task;
		if (!(await panel.detail.update({ repeat }, { repeat }))) return;
		// On a done task the next one is made at once.
		const note = nextNote(tasks.get(id) ?? task);
		if (note) toast.success(note);
	}
</script>

{#snippet content()}
	{#if task.repeat}
		<RepeatIcon size={14} class="shrink-0 text-muted" aria-hidden="true" />
	{/if}
	<span class="truncate {task.repeat ? '' : 'text-subtle'}">{text}</span>
{/snippet}

{#if task.repeat_next}
	<a
		href={panel.href(task.repeat_next.ref)}
		class={propButton}
		aria-label="{t('repeat.next')}: {task.repeat_next.ref}, {nextDay(task) ?? ''}"
	>
		<TaskRef ref={task.repeat_next.ref} />
		<span class="truncate">{nextDay(task)}</span>
	</a>
{:else if panel.canEdit}
	<Menu>
		{#snippet trigger(props)}
			<button {...props} type="button" class={propButton} aria-label="{t('prop.repeat')}: {text}">
				{@render content()}
			</button>
		{/snippet}
		<MenuRadioGroup value={task.repeat ?? 'never'} {options} closeOnSelect onchange={set} />
	</Menu>
{:else}
	<span class="flex h-8 min-w-0 items-center gap-2 text-sm">{@render content()}</span>
{/if}
