<script lang="ts">
	/** A loading placeholder; size it with classes: <Skeleton class="h-4 w-40" />. */
	let { class: className = 'h-4 w-full', circle = false }: { class?: string; circle?: boolean } =
		$props();
</script>

<div
	class="animate-shimmer bg-[linear-gradient(90deg,var(--sunken)_25%,var(--line)_50%,var(--sunken)_75%)] bg-[length:200%_100%] {circle
		? 'rounded-full'
		: 'rounded-md'} {className}"
	aria-hidden="true"
></div>
