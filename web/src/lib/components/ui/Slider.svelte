<script lang="ts">
	/**
	 * One value on a track. Arrow keys, Home and End work on the thumb.
	 *
	 *   <Slider bind:value={zoom} min={1} max={5} step={0.01} label="Size" />
	 */
	import { Slider as S } from 'bits-ui';

	interface Props {
		value?: number;
		min?: number;
		max?: number;
		step?: number;
		/** Required: the accessible name. */
		label: string;
		disabled?: boolean;
		onchange?: (value: number) => void;
		class?: string;
	}
	let {
		value = $bindable(0),
		min = 0,
		max = 100,
		step = 1,
		label,
		disabled = false,
		onchange,
		class: className = ''
	}: Props = $props();
</script>

<S.Root
	type="single"
	bind:value
	{min}
	{max}
	{step}
	{disabled}
	onValueChange={(v) => onchange?.(v)}
	class="relative flex h-5 w-full touch-none items-center select-none data-[disabled]:opacity-50 touch:h-11 {className}"
>
	<span class="relative h-1.5 w-full grow overflow-hidden rounded-full bg-line-strong">
		<S.Range class="absolute h-full bg-accent" />
	</span>
	<S.Thumb
		index={0}
		aria-label={label}
		class="block size-5 cursor-grab rounded-full border border-line-strong bg-white shadow-sm transition-transform duration-150 before:absolute before:-inset-3 hover:scale-110 active:scale-110 active:cursor-grabbing touch:size-6"
	/>
</S.Root>
