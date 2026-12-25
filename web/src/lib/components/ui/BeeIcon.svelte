<script lang="ts" module>
	import type { LucideIconData } from '@lucide/svelte';

	/** Body, stripes, wings, feelers: from above, on lucide's grid of 24. */
	const bee: LucideIconData = {
		name: 'bee',
		size: 24,
		node: [
			['path', { d: 'M7.5 12.5a4.5 4.5 0 0 1 9 0v4a4.5 4.5 0 0 1-9 0z' }],
			['path', { d: 'M7.5 12.5h9M7.5 16.7h9' }],
			['path', { d: 'M7.5 12.5C4 13 2 11.5 2 9c0-3 4-3.5 6.5 0' }],
			['path', { d: 'M16.5 12.5c3.5.5 5.5-1 5.5-3.5 0-3-4-3.5-6.5 0' }],
			['path', { d: 'M10 8.2 8.5 3.5M14 8.2l1.5-4.7' }]
		]
	};
</script>

<script lang="ts">
	/**
	 * The assistant's mark: a bee as a stroke icon, used like any lucide icon (`size`, `strokeWidth`,
	 * `class`, the colour of the text). The bee of the logo is `Logo`.
	 */
	import { Icon, type LucideProps } from '@lucide/svelte';

	let props: LucideProps = $props();
</script>

<Icon {...props} icon={bee} />
