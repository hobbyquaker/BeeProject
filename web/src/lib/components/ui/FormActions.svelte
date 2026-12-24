<script lang="ts">
	/**
	 * How every dialog and form ends: "Cancel", then the action, on the right. In a Dialog it is the bar at the
	 * bottom (also when it stands in a form inside the dialog), elsewhere a row of small buttons.
	 *
	 *   <FormActions submit="Create" oncancel={close} busy={saving} disabled={!valid} form="my-form" />
	 *
	 * Without `onsubmit` the action is a submit button, so Enter does the same. `children` stand on the left:
	 * a second way to finish, "remove", an extra field.
	 */
	import type { Snippet } from 'svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { actionsPlace } from './ActionsPlace.svelte';
	import Button from './Button.svelte';

	interface Props {
		/** The action in a word: "Save", "Create project". */
		submit: string;
		oncancel: () => void;
		/** Another word than "Cancel", where nothing is left to be cancelled. */
		cancel?: string;
		/** For an action that is not a form's. */
		onsubmit?: () => void;
		/** The id of the form, when the buttons stand outside of it (the footer of a Dialog). */
		form?: string;
		busy?: boolean;
		disabled?: boolean;
		danger?: boolean;
		/** Focus the action when the dialog opens (a question without fields). */
		autofocus?: boolean;
		children?: Snippet;
	}
	let {
		submit,
		oncancel,
		cancel,
		onsubmit,
		form,
		busy = false,
		disabled = false,
		danger = false,
		autofocus = false,
		children
	}: Props = $props();

	const place = actionsPlace();
	const size = place === 'inline' ? 'sm' : 'md';
	const bar = {
		inline: '',
		footer: 'w-full',
		// Reaches over the padding of the dialog's text and stays in sight while that scrolls.
		dialog:
			'sticky -bottom-5 z-10 -mx-5 -mb-5 mt-2 border-t border-line bg-surface px-5 py-3.5 sm:-mx-6 sm:px-6'
	}[place];
</script>

<div class="flex flex-wrap items-center gap-2 {bar}">
	{@render children?.()}
	<div
		class="ml-auto flex items-center gap-2 {place === 'inline'
			? ''
			: 'max-sm:flex-1 max-sm:[&>*:last-child]:flex-1'}"
	>
		<Button {size} disabled={busy} onclick={oncancel}>{cancel ?? t('common.cancel')}</Button>
		<Button
			{size}
			variant={danger ? 'danger' : 'primary'}
			type={onsubmit ? 'button' : 'submit'}
			{form}
			{disabled}
			{autofocus}
			loading={busy}
			onclick={onsubmit}
		>
			{submit}
		</Button>
	</div>
</div>
