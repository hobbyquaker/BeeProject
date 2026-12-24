<script lang="ts">
	/**
	 * Who does a task, as small as it gets: one picture, or up to three overlapping ones and "+2".
	 * Nothing for nobody.
	 */
	import type { User } from '$lib/api';
	import Avatar, { type AvatarSize } from './Avatar.svelte';
	import AvatarStack from './AvatarStack.svelte';

	interface Props {
		users: readonly Pick<User, 'id' | 'name' | 'avatar_url'>[];
		size?: AvatarSize;
		tooltip?: boolean;
		class?: string;
	}
	let { users, size = 'sm', tooltip = false, class: className = '' }: Props = $props();
</script>

{#if users.length === 1}
	<Avatar user={users[0]} {size} {tooltip} class={className} />
{:else if users.length > 1}
	<AvatarStack {users} {size} {tooltip} pictures={3} class="shrink-0 {className}" />
{/if}
