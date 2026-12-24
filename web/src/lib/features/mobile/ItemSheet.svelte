<script lang="ts">
	/** Everything else about one thing to buy: see it at the shop, order, change, remove. */
	import { ExternalLink, ListTodo, Pencil, Trash2, Truck } from '@lucide/svelte';
	import { Button, Dialog, toast } from '$lib/components/ui';
	import ItemForm from '$lib/features/shopping/ItemForm.svelte';
	import ItemNote from '$lib/features/shopping/ItemNote.svelte';
	import {
		changes,
		draftOf,
		webUrl,
		type Draft,
		type VendorEntry
	} from '$lib/features/shopping/logic';
	import { titleOf } from '$lib/features/task/title';
	import { t as shopping } from '$lib/features/shopping/messages';
	import { attempt, type ProjectShopping } from '$lib/features/shopping/store.svelte';
	import { formatMoney, t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { t } from './messages';

	interface Props {
		entry: VendorEntry | null;
		shop: ProjectShopping;
		onclose: () => void;
	}
	let { entry, shop, onclose }: Props = $props();

	/** Stays while the sheet slides out. */
	let shown = $state.raw<VendorEntry | null>(null);
	let editing = $state(false);
	$effect(() => {
		if (!entry) return;
		shown = entry;
		editing = false;
	});
	const item = $derived(shown && (shop.find(shown.item.id) ?? shown.item));
	const url = $derived(webUrl(item?.url));
	const canEdit = $derived(currentProject.canEdit);

	async function save(draft: Draft) {
		if (!item) return;
		await shop.update(item, changes(item, draft));
		onclose();
	}
	async function remove() {
		if (!item) return;
		const { name } = item;
		onclose();
		try {
			const undo = await shop.remove(item);
			toast.info(shopping('item.removed', { name }), {
				action: { label: core('common.undo'), run: () => void attempt(undo()) }
			});
		} catch (e) {
			toast.error(e);
		}
	}
	const price = $derived(
		item?.unit_price_cents == null
			? null
			: `${item.quantity} × ${formatMoney(item.unit_price_cents, currentProject.currency)}`
	);
</script>

<Dialog
	open={entry !== null}
	title={item?.name ?? ''}
	description={[item?.vendor, price].filter(Boolean).join(' · ') || undefined}
	{onclose}
>
	{#if item && editing}
		<ItemForm
			initial={draftOf(item)}
			currency={currentProject.currency}
			onsave={save}
			oncancel={() => (editing = false)}
		/>
	{:else if item && shown}
		{#if item.note}<div class="mb-4"><ItemNote note={item.note} /></div>{/if}
		<div class="flex flex-col gap-2 [&>*]:justify-start">
			{#if url}
				<Button href={url} target="_blank" rel="noopener noreferrer" icon={ExternalLink} size="lg">
					<span class="truncate">
						{t('shop.openAt', { vendor: item.vendor ?? t('shop.link') })}
					</span>
				</Button>
			{/if}
			{#if canEdit && item.state !== 'bought'}
				<Button
					icon={Truck}
					size="lg"
					onclick={() => {
						void attempt(shop.setState(item, item.state === 'ordered' ? 'open' : 'ordered'));
						onclose();
					}}
				>
					{item.state === 'ordered' ? shopping('item.unorder') : shopping('item.order')}
				</Button>
			{/if}
			{#if canEdit}
				<Button icon={Pencil} size="lg" onclick={() => (editing = true)}>
					{core('common.edit')}
				</Button>
			{/if}
			<Button
				icon={ListTodo}
				size="lg"
				onclick={() => {
					const { ref } = shown!.task;
					onclose();
					void taskPanel.open(ref);
				}}
			>
				<span class="truncate">{t('shop.toTask')}: {titleOf(shown.task)}</span>
			</Button>
			{#if canEdit}
				<Button icon={Trash2} size="lg" variant="ghost" class="!text-danger-text" onclick={remove}>
					{core('common.remove')}
				</Button>
			{/if}
		</div>
	{/if}
</Dialog>
