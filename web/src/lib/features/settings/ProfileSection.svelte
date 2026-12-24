<script lang="ts">
	import { ImagePlus } from '@lucide/svelte';
	import { Avatar, Button, Card } from '$lib/components/ui';
	import { profile } from '$lib/features/profile';
	import SettingsSection from '$lib/features/projects/settings/SettingsSection.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { t } from './messages';
</script>

{#if session.user}
	<SettingsSection title={t('profile.title')} description={t('profile.source')}>
		<Card class="flex flex-wrap items-center gap-4">
			<Avatar user={session.user} size="lg" />
			<div class="min-w-0 flex-1">
				<p class="truncate font-semibold text-fg">{session.user.name}</p>
				<p class="truncate text-sm text-muted">{session.user.email}</p>
			</div>
			<Button icon={ImagePlus} onclick={() => profile.open()}>{t('profile.picture')}</Button>
		</Card>
	</SettingsSection>
{/if}
