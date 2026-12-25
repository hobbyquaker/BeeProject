<script lang="ts" module>
	export type AvatarSize = 'xs' | 'sm' | 'md' | 'lg' | 'xl' | '2xl';
	export const avatarSizes: Record<AvatarSize, string> = {
		xs: 'size-5 text-[0.5625rem]',
		sm: 'size-6 text-[0.625rem]',
		md: 'size-8 text-xs',
		lg: 'size-10 text-sm',
		xl: 'size-16 text-xl',
		'2xl': 'size-24 text-3xl'
	};
</script>

<script lang="ts">
	/**
	 * A person (D-14): their picture, or their initials on a colour derived from the user id.
	 * `user={null}` shows the "nobody" placeholder (an unassigned task).
	 */
	import { UserRound } from '@lucide/svelte';
	import type { User } from '$lib/api';
	import { t } from '$lib/i18n/index.svelte';
	import { people } from '$lib/stores/people.svelte';
	import { colorForId, initials } from '$lib/utils/color';
	import Tooltip from './Tooltip.svelte';

	interface Props {
		user: Pick<User, 'id' | 'name' | 'avatar_url'> | null | undefined;
		size?: AvatarSize;
		/** Show the name on hover and focus. */
		tooltip?: boolean;
		/** A ring in the surface colour, for overlapping avatars. */
		ring?: boolean;
		/** The next picture lies over its right edge: one initial, in the part one sees. */
		covered?: boolean;
		class?: string;
	}
	let {
		user,
		size = 'sm',
		tooltip = false,
		ring = false,
		covered = false,
		class: className = ''
	}: Props = $props();

	let failedUrl = $state<string | null>(null);
	// The newest picture known, also when `user` is a copy from an older response (item 40).
	const url = $derived(user ? people.avatarUrl(user) : null);
	const src = $derived(url && url !== failedUrl ? url : null);
	const name = $derived(user?.name ?? t('common.unassigned'));
	const base = $derived(
		`relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full font-semibold select-none ${avatarSizes[size]} ${ring ? 'ring-surface ring-2' : ''} ${className}`
	);
</script>

<Tooltip text={name} disabled={!tooltip}>
	{#if !user}
		<span
			class="{base} border border-dashed border-line-strong text-subtle"
			role="img"
			aria-label={name}
		>
			<UserRound class="size-[58%]" strokeWidth={2} aria-hidden="true" />
		</span>
	{:else if src}
		<img
			{src}
			alt={name}
			class="{base} bg-sunken object-cover"
			loading="lazy"
			decoding="async"
			referrerpolicy="no-referrer"
			onerror={() => (failedUrl = src)}
		/>
	{:else}
		<span
			class="{base} tracking-tight text-white"
			style="background-color: {colorForId(user.id)}"
			role="img"
			aria-label={name}
		>
			<span aria-hidden="true" class={covered ? 'pr-[0.4em]' : ''}>
				{covered ? [...initials(user.name)][0] : initials(user.name)}
			</span>
		</span>
	{/if}
</Tooltip>
