<script lang="ts">
	/**
	 * A small amber bubble with a number: something new or chosen (unread notifications, active filters).
	 * Dark text on honey in both themes. Shows nothing for zero. How many things a view has is not this but
	 * `<PageHeader count>`.
	 */
	interface Props {
		count: number;
		/** Larger numbers become "99+". */
		max?: number;
		size?: 'sm' | 'md';
		class?: string;
	}
	let { count, max = 99, size = 'sm', class: className = '' }: Props = $props();
	const sizes = {
		sm: 'h-4 min-w-4 px-1 text-[0.625rem]',
		md: 'h-6 min-w-6 px-1.5 text-xs'
	};
</script>

{#if count > 0}
	<span
		class="flex shrink-0 items-center justify-center rounded-full bg-accent leading-none font-bold text-on-accent tabular {sizes[
			size
		]} {className}"
	>
		{count > max ? `${max}+` : count}
	</span>
{/if}
