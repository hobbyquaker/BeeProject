<script lang="ts">
	/** Move a page without dragging: under which page, and at which place there. */
	import { untrack } from 'svelte';
	import { Dialog, Field, FormActions, Select, toast } from '$lib/components/ui';
	import { movePage } from './actions';
	import { t } from './messages';
	import PagePicker from './PagePicker.svelte';
	import { wiki } from './wiki.svelte';

	const path = $derived(wiki.moving);
	const entry = $derived(path === null ? undefined : wiki.index.get(path));
	/** The title stays while the dialog closes. */
	let title = $state('');
	let parent = $state('');
	let position = $state('');
	let busy = $state(false);

	const LAST = 'last';
	const FIRST = 'first';

	// Only when it opens: a change by somebody else must not undo what is chosen here.
	$effect(() => {
		if (path !== null) untrack(begin);
	});
	function begin() {
		if (!entry) return;
		title = entry.node.title;
		parent = entry.parent?.path ?? '';
		position = entry.at === 0 ? FIRST : `after:${entry.siblings[entry.at - 1].path}`;
	}

	const siblings = $derived(
		(parent ? (wiki.index.get(parent)?.node.children ?? []) : wiki.tree).filter(
			(n) => n.path !== path
		)
	);
	const places = $derived([
		{ value: FIRST, label: t('move.first') },
		...siblings.map((s) => ({
			value: `after:${s.path}`,
			label: t('move.after', { title: s.title })
		}))
	]);
	const chosen = $derived(
		places.some((p) => p.value === position) && position !== LAST ? position : places.at(-1)!.value
	);

	async function submit() {
		if (path === null) return;
		const at = places.findIndex((p) => p.value === chosen);
		busy = true;
		const ok = await movePage(path, {
			parent_path: parent,
			before_path: siblings[at]?.path ?? null
		});
		busy = false;
		if (!ok) return;
		wiki.moving = null;
		toast.success(t('move.done', { title }));
	}
</script>

<Dialog
	open={path !== null}
	onclose={() => (wiki.moving = null)}
	title={t('move.title', { title: entry?.node.title ?? title })}
>
	<form
		id="move-page"
		class="flex flex-col gap-4"
		onsubmit={(e) => {
			e.preventDefault();
			void submit();
		}}
	>
		<Field label={t('move.where')}>
			<PagePicker
				bind:value={parent}
				label={t('move.where')}
				except={path ?? undefined}
				onpick={() => (position = LAST)}
			/>
		</Field>
		<Select
			label={t('move.position')}
			value={chosen}
			items={places}
			onchange={(v) => (position = String(v))}
		/>
	</form>
	{#snippet footer()}
		<FormActions
			form="move-page"
			submit={t('move.submit')}
			{busy}
			oncancel={() => (wiki.moving = null)}
		/>
	{/snippet}
</Dialog>
