<script lang="ts">
	/** Everything one can do with a booking besides the next step. */
	import {
		CalendarDays,
		CornerUpRight,
		Ellipsis,
		ListTree,
		Pencil,
		Trash2,
		Undo2,
		UserPlus,
		UserX,
		Wallet
	} from '@lucide/svelte';
	import type { Commission } from '$lib/api';
	import { IconButton, Menu, MenuItem, MenuSeparator } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { nameOf } from './format';
	import { isBooked, partlyPaid } from './logic';
	import { t } from './messages';
	import MoveDialog from './MoveDialog.svelte';
	import { apply, remove, turnDown, unpay, type StepRunner } from './steps.svelte';
	import type { CommissionData } from './store.svelte';

	interface Props {
		commission: Commission;
		store: CommissionData;
		step: StepRunner;
		onedit: () => void;
		/** Plan another offer for the same job. */
		onanother?: () => void;
		class?: string;
	}
	let { commission: c, store, step, onedit, onanother, class: className = '' }: Props = $props();

	let moving = $state(false);
	/** Subtasks are one level deep: only a task at the top can get one. */
	const splittable = $derived(tasks.get(c.task_id)?.parent_id === null);
</script>

<Menu align="end">
	{#snippet trigger(props)}
		<IconButton
			{...props}
			icon={Ellipsis}
			size="sm"
			label={t('card.menu', { name: nameOf(c) })}
			class={className}
		/>
	{/snippet}
	<MenuItem icon={Pencil} onselect={onedit}>{t('card.edit')}</MenuItem>
	{#if isBooked(c) && c.appointment_start && c.state !== 'done'}
		<MenuItem icon={CalendarDays} onselect={() => (step.asking = 'date')}>
			{t('do.changeDate')}
		</MenuItem>
	{/if}
	{#if onanother && !isBooked(c)}
		<MenuItem icon={UserPlus} onselect={onanother}>{t('compare.another')}</MenuItem>
	{/if}
	{#if c.paid}
		<MenuItem icon={Undo2} onselect={() => void step.run(() => unpay(store, c))}>
			{t('card.unpay')}
		</MenuItem>
	{:else if c.state === 'commissioned'}
		<MenuItem icon={Wallet} onselect={() => step.start('pay')}>
			{partlyPaid(c) ? t('do.payRest') : t('do.pay')}
		</MenuItem>
	{/if}
	{#if c.state === 'rejected'}
		<MenuItem
			icon={Undo2}
			onselect={() =>
				void step.run(() =>
					apply(store, c, { state: c.quote_cents === null ? 'planned' : 'quoted' })
				)}
		>
			{t('card.reopen')}
		</MenuItem>
	{:else}
		<MenuItem icon={UserX} onselect={() => void step.run(() => turnDown(store, [c]))}>
			{t('card.reject')}
		</MenuItem>
	{/if}
	<MenuSeparator />
	{#if splittable}
		<MenuItem icon={ListTree} onselect={() => step.split()}>{t('card.split')}</MenuItem>
	{/if}
	<MenuItem icon={CornerUpRight} onselect={() => (moving = true)}>{t('card.move')}</MenuItem>
	<MenuSeparator />
	<MenuItem icon={Trash2} danger onselect={() => void remove(store, c)}>
		{core('common.delete')}
	</MenuItem>
</Menu>

<MoveDialog bind:open={moving} commission={c} {store} />
