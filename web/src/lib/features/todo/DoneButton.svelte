<script lang="ts">
	/**
	 * The round box to tick a task off. The hit area is larger than the circle (44 px on touch);
	 * the check previews on hover and pops in when ticked.
	 */
	import { Check } from '@lucide/svelte';

	interface Props {
		label: string;
		/** Ticked: the change is on its way. */
		ticked?: boolean;
		disabled?: boolean;
		/** Diameter in pixels. */
		size?: number;
		onclick: () => void;
	}
	let { label, ticked = false, disabled = false, size = 20, onclick }: Props = $props();
</script>

<button
	type="button"
	aria-label={label}
	title={label}
	aria-pressed={ticked}
	disabled={disabled && !ticked}
	onclick={() => !ticked && onclick()}
	style="width: {size}px; height: {size}px"
	class="group/tick relative flex shrink-0 items-center justify-center rounded-full border-[1.75px] transition-[background-color,border-color,color,transform] duration-150 before:absolute before:-inset-2.5 active:scale-90 disabled:opacity-50 touch:before:-inset-3
	{ticked
		? 'border-success bg-success text-white'
		: 'border-line-strong bg-surface text-transparent hover:border-success hover:bg-success-soft hover:text-success-text'}"
>
	<Check
		size={size * 0.62}
		strokeWidth={3.2}
		aria-hidden="true"
		class={ticked ? 'animate-pop-in' : ''}
	/>
</button>
