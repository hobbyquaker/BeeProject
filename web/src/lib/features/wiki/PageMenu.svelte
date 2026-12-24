<script lang="ts">
	/** The menu of a page: in its head and on its row in the tree. */
	import {
		Ellipsis,
		FilePlus2,
		FolderInput,
		History,
		Link as LinkIcon,
		Printer,
		Trash2
	} from '@lucide/svelte';
	import { IconButton, Menu, MenuItem, MenuSeparator } from '$lib/components/ui';
	import { copyLink, deletePage } from './actions';
	import { t } from './messages';
	import { newPageHref, pageHref, printHref } from './text';
	import { wiki } from './wiki.svelte';

	interface Props {
		path: string;
		title: string;
		size?: 'sm' | 'md';
		open?: boolean;
		class?: string;
		/** For the row in the tree, which is one Tab stop. */
		tabindex?: number;
	}
	let {
		path,
		title,
		size = 'md',
		open = $bindable(false),
		class: className = '',
		tabindex
	}: Props = $props();

	const below = $derived((wiki.index.get(path)?.node.children.length ?? 0) > 0);
</script>

<Menu bind:open align="end">
	{#snippet trigger(props)}
		<IconButton
			{...props}
			icon={Ellipsis}
			{size}
			{tabindex}
			tooltip={size === 'md'}
			label={size === 'md' ? t('action.more') : t('nav.actions', { title })}
			class={className}
		/>
	{/snippet}
	<MenuItem icon={FilePlus2} href={newPageHref(path)}>{t('action.newChild')}</MenuItem>
	<MenuItem icon={FolderInput} onselect={() => (wiki.moving = path)}>{t('action.move')}</MenuItem>
	<MenuItem icon={History} href={pageHref(path, 'history')}>{t('action.history')}</MenuItem>
	<MenuSeparator />
	<MenuItem icon={LinkIcon} onselect={() => copyLink(path)}>{t('action.copyLink')}</MenuItem>
	<MenuItem icon={Printer} href={printHref(path)}>{t('action.print')}</MenuItem>
	{#if below}
		<MenuItem icon={Printer} href={printHref(path, true)}>{t('action.printBelow')}</MenuItem>
	{/if}
	<MenuSeparator />
	<MenuItem icon={Trash2} danger onselect={() => deletePage(path, title)}>
		{t('action.delete')}
	</MenuItem>
</Menu>
