<script lang="ts">
	/**
	 * The big circle to tick something off. The whole left edge of the row belongs to it, so the
	 * thumb does not have to aim. A second tap takes the tick back, where the caller allows that.
	 */
	import { Check } from '@lucide/svelte';

	interface Props {
		label: string;
		ticked: boolean;
		disabled?: boolean;
		small?: boolean;
		class?: string;
		onclick: () => void;
	}
	let {
		label,
		ticked,
		disabled = false,
		small = false,
		class: className = '',
		onclick
	}: Props = $props();
</script>

<button
	type="button"
	role="checkbox"
	aria-checked={ticked}
	aria-label={label}
	{disabled}
	{onclick}
	class="group/tick relative flex w-14 shrink-0 items-start justify-center self-stretch focus-visible:-outline-offset-4 {small
		? 'pt-2.5 pb-2.5'
		: 'pt-3.5 pb-3.5'} {className}"
>
	<span
		class="flex items-center justify-center rounded-full border-2 transition-[background-color,border-color,transform] duration-150 group-active/tick:scale-90 {small
			? 'size-6'
			: 'size-7'} {ticked
			? 'border-success bg-success text-white'
			: 'border-line-strong bg-surface text-transparent group-active/tick:border-success'} {disabled &&
		!ticked
			? 'opacity-50'
			: ''}"
	>
		<Check
			size={small ? 14 : 17}
			strokeWidth={3.2}
			aria-hidden="true"
			class={ticked ? 'animate-pop-in' : ''}
		/>
	</span>
</button>
