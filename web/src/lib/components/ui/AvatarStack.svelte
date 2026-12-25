<script lang="ts">
	/** Several people overlapping, with "+3" for the rest. */
	import type { User } from '$lib/api';
	import { t } from '$lib/i18n/index.svelte';
	import Avatar, { avatarSizes, type AvatarSize } from './Avatar.svelte';
	import Tooltip from './Tooltip.svelte';

	interface Props {
		users: readonly Pick<User, 'id' | 'name' | 'avatar_url'>[];
		/** At most this many circles, the "+3" included. */
		max?: number;
		/** Instead of `max`: this many pictures, and "+2" after them for the rest. */
		pictures?: number;
		size?: AvatarSize;
		tooltip?: boolean;
		class?: string;
	}
	let {
		users,
		max = 4,
		pictures,
		size = 'sm',
		tooltip = true,
		class: className = ''
	}: Props = $props();

	const shown = $derived(users.slice(0, pictures ?? (users.length > max ? max - 1 : max)));
	const rest = $derived(users.slice(shown.length));
	// On the pictures themselves: a Tooltip's wrapper has no box, so `-space-x` on the row does nothing.
	const overlap = $derived(size === 'xs' || size === 'sm' ? '-ml-1.5' : '-ml-2');
</script>

<div class="flex items-center {className}">
	{#each shown as user, i (user.id)}
		<Avatar
			{user}
			{size}
			{tooltip}
			ring
			covered={i < shown.length - 1 || rest.length > 0}
			class={i > 0 ? overlap : ''}
		/>
	{/each}
	{#if rest.length > 0}
		<Tooltip text={rest.map((u) => u.name).join(', ')} disabled={!tooltip}>
			<span
				class="relative inline-flex shrink-0 items-center justify-center rounded-full bg-sunken font-semibold text-muted tabular ring-2 ring-surface {overlap} {avatarSizes[
					size
				]}"
				role="img"
				aria-label={t('common.moreCount', { count: rest.length })}
			>
				+{rest.length}
			</span>
		</Tooltip>
	{/if}
</div>
