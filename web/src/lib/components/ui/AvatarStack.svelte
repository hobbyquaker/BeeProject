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
</script>

<div
	class="flex items-center {size === 'xs' || size === 'sm'
		? '-space-x-1.5'
		: '-space-x-2'} {className}"
>
	{#each shown as user (user.id)}
		<Avatar {user} {size} {tooltip} ring />
	{/each}
	{#if rest.length > 0}
		<Tooltip text={rest.map((u) => u.name).join(', ')} disabled={!tooltip}>
			<span
				class="relative inline-flex shrink-0 items-center justify-center rounded-full bg-sunken font-semibold text-muted tabular ring-2 ring-surface {avatarSizes[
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
