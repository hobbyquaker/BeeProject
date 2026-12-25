<script lang="ts">
	/** Who is in the project and what they may do. */
	import { Eye, Hammer, KeyRound, LogOut, UserMinus, UserPlus } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ROLES, type Member, type ProjectDetail, type Role, type User } from '$lib/api';
	import {
		Avatar,
		Badge,
		Button,
		Card,
		confirm,
		IconButton,
		Select,
		toast
	} from '$lib/components/ui';
	import type { IconComponent } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { isLastOwner } from '../logic';
	import { t } from '../messages';
	import Explainer from './Explainer.svelte';
	import ReadonlyNote from './ReadonlyNote.svelte';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';

	interface Props {
		project: ProjectDetail;
		/** Called before leaving the page for good (the person left the project). */
		onleave?: () => void;
	}
	let { project, onleave }: Props = $props();

	const isOwner = $derived(project.role === 'owner');
	const members = $derived(project.members);
	const roleItems = $derived(ROLES.map((r) => ({ value: r, label: core(`role.${r}`) })));
	const roleIcons: Record<Role, IconComponent> = { owner: KeyRound, member: Hammer, viewer: Eye };

	let users = $state<User[] | null>(null);
	const candidates = $derived(
		(users ?? [])
			.filter((u) => !members.some((m) => m.user.id === u.id))
			.sort((a, b) => a.name.localeCompare(b.name))
	);

	onMount(() => {
		if (project.role !== 'owner') return;
		const load = () =>
			api.users
				.list()
				.then((list) => (users = list))
				.catch((e) => toast.error(e));
		void load();
		// Someone who just signed in for the first time shows up when one comes back to the tab.
		const onVisible = () => {
			if (document.visibilityState === 'visible') void load();
		};
		document.addEventListener('visibilitychange', onVisible);
		return () => document.removeEventListener('visibilitychange', onVisible);
	});

	function put(member: Member) {
		const list = currentProject.members;
		currentProject.patch({
			members: list.some((m) => m.user.id === member.user.id)
				? list.map((m) => (m.user.id === member.user.id ? member : m))
				: [...list, member]
		});
	}

	async function changeRole(member: Member, role: Role | null) {
		if (!role || role === member.role) return;
		const me = session.isMe(member.user.id);
		if (
			me &&
			!(await confirm({
				title: t('members.demoteTitle'),
				body: t('members.demoteBody'),
				confirmLabel: t('members.demoteConfirm')
			}))
		)
			return;
		put({ ...member, role });
		try {
			await api.projects.setMember(project.id, member.user.id, role);
			if (me) currentProject.patch({ role });
		} catch (e) {
			toast.error(e);
			void currentProject.refresh();
		}
	}

	async function remove(member: Member) {
		const me = session.isMe(member.user.id);
		const name = member.user.name;
		const ok = await confirm({
			title: me ? t('members.leaveTitle') : t('members.removeTitle', { name }),
			body: me
				? t(isOwner ? 'members.leaveBody' : 'members.leaveBodyMember')
				: t('members.removeBody', { name }),
			confirmLabel: me ? t('members.leave') : core('common.remove'),
			danger: true
		});
		if (!ok) return;
		const { id, name: projectName } = project;
		if (me) {
			// Go first, then leave: the server tells this tab too (`project.updated`), and while the
			// project is still open that event would refetch it and flash "no such project".
			onleave?.();
			await goto('/', { replace: true });
			try {
				await api.projects.removeMember(id, member.user.id);
			} catch (e) {
				toast.error(e);
				void projects.load(true);
				return;
			}
			projects.remove(id);
			toast.success(t('members.left', { name: projectName }));
			return;
		}
		try {
			await api.projects.removeMember(id, member.user.id);
		} catch (e) {
			toast.error(e);
			void currentProject.refresh();
			return;
		}
		currentProject.patch({
			members: currentProject.members.filter((m) => m.user.id !== member.user.id)
		});
		toast.success(t('members.removed', { name }));
	}

	let pickedId = $state<number | null>(null);
	let newRole = $state<Role>('member');
	let adding = $state(false);
	const picked = $derived(candidates.find((u) => u.id === pickedId));

	async function add(e: SubmitEvent) {
		e.preventDefault();
		if (!picked || adding) return;
		adding = true;
		const { name } = picked;
		try {
			put(await api.projects.setMember(project.id, picked.id, newRole));
			pickedId = null;
			toast.success(t('members.added', { name }));
		} catch (err) {
			toast.error(err);
		} finally {
			adding = false;
		}
	}
</script>

<div class="flex flex-col gap-8">
	{#if !isOwner}<ReadonlyNote text={t('readonly.owner')} />{/if}

	<SettingsSection title={t('members.title')} description={t('members.body')}>
		<Card padding="none">
			<ul>
				{#each members as member (member.user.id)}
					{const me = $derived(session.isMe(member.user.id))}
					{const last = $derived(isLastOwner(members, member.user.id))}
					<li class="border-b border-line px-4 py-3 last:border-0 sm:px-5">
						<div class="flex flex-wrap items-center gap-x-3 gap-y-2 sm:flex-nowrap">
							<Avatar user={member.user} size="lg" />
							<div class="min-w-0 flex-1">
								<p class="flex items-center gap-2 text-sm font-medium text-fg">
									<span class="truncate">{member.user.name}</span>
									{#if me}<Badge size="sm">{t('members.you')}</Badge>{/if}
								</p>
								<p class="truncate text-[0.8125rem] text-muted">{member.user.email}</p>
							</div>
							{#if isOwner}
								<Select
									aria-label={t('members.role', { name: member.user.name })}
									items={roleItems}
									bind:value={() => member.role, (r) => void changeRole(member, r)}
									disabled={last}
									class="shrink-0 max-sm:order-last max-sm:ml-[3.25rem] max-sm:w-[calc(100%-3.25rem)] sm:w-36"
								/>
								<IconButton
									icon={me ? LogOut : UserMinus}
									label={me ? t('members.leave') : t('members.remove', { name: member.user.name })}
									class="hover:!text-danger-text"
									disabled={last}
									onclick={() => remove(member)}
								/>
							{:else}
								<span class="text-[0.8125rem] text-muted">{core(`role.${member.role}`)}</span>
								{#if me}
									<!-- Everyone may leave by themselves; removing others is the owners' business. -->
									<Button
										size="sm"
										icon={LogOut}
										class="shrink-0 hover:!text-danger-text max-sm:order-last max-sm:ml-[3.25rem] max-sm:w-[calc(100%-3.25rem)]"
										onclick={() => remove(member)}
									>
										{t('members.leave')}
									</Button>
								{/if}
							{/if}
						</div>
						{#if isOwner && last}
							<p class="mt-1.5 pl-[3.25rem] text-xs text-pretty text-muted">
								{me ? t('members.lastOwnerYou') : t('members.lastOwner')}
							</p>
						{/if}
					</li>
				{/each}
			</ul>
		</Card>
	</SettingsSection>

	{#if isOwner && users}
		<SettingsSection
			title={t('members.add')}
			description={candidates.length > 0 ? t('members.addHint') : undefined}
		>
			<Card>
				{#if candidates.length > 0}
					<form onsubmit={add} class="flex flex-wrap items-end gap-3">
						<Select
							label={t('members.pick')}
							placeholder={t('members.pick')}
							items={candidates.map((u) => ({ value: u.id, label: u.name }))}
							bind:value={() => picked?.id ?? null, (v) => (pickedId = v)}
							class="min-w-0 flex-1 basis-56"
						>
							{#snippet item(it)}
								{const user = $derived(candidates.find((u) => u.id === it.value))}
								{#if user}
									<Avatar {user} size="xs" />
									<span class="truncate">{user.name}</span>
									<span class="truncate text-xs text-subtle">{user.email}</span>
								{/if}
							{/snippet}
						</Select>
						<Select
							label={t('members.newRole')}
							items={roleItems}
							bind:value={newRole}
							class="w-36 shrink-0"
						/>
						<Button
							type="submit"
							variant="primary"
							icon={UserPlus}
							loading={adding}
							disabled={!picked}
						>
							{t('members.addAction')}
						</Button>
					</form>
				{:else}
					<p class="text-sm text-pretty text-muted">{t('members.nobodyLeft')}</p>
				{/if}
			</Card>
		</SettingsSection>
	{/if}

	<Explainer
		title={t('members.roles')}
		items={ROLES.map((r) => ({ key: r, term: core(`role.${r}`), text: t(`role.${r}`) }))}
	>
		{#snippet icon(r)}
			{const Icon = $derived(roleIcons[r])}
			<Icon size={15} strokeWidth={1.9} class="text-muted" aria-hidden="true" />
		{/snippet}
	</Explainer>
</div>
