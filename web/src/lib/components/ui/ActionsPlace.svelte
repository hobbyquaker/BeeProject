<script lang="ts" module>
	import { getContext, setContext, type Snippet } from 'svelte';

	/** `dialog`: in the text of a dialog, `footer`: in its bar of buttons, `inline`: on a page or in a card. */
	export type Place = 'dialog' | 'footer' | 'inline';
	const KEY = Symbol('actions place');
	export const actionsPlace = (): Place => getContext<Place | undefined>(KEY) ?? 'inline';
</script>

<script lang="ts">
	/** Tells the FormActions inside where they are. Used by Dialog. */
	let { place, children }: { place: Place; children: Snippet } = $props();
	// svelte-ignore state_referenced_locally
	setContext(KEY, place);
</script>

{@render children()}
