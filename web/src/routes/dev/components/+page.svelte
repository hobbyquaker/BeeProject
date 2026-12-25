<script lang="ts">
	/**
	 * The design system on one page: every component of lib/components/ui in both themes.
	 * Open it at /dev/components (no sign-in needed).
	 */
	import {
		Bell,
		Ellipsis,
		Kanban,
		ListTodo,
		Mail,
		Moon,
		Pencil,
		Plus,
		Search,
		Sun,
		Trash2
	} from '@lucide/svelte';
	import type { Priority, StatusCategory, User } from '$lib/api';
	import { PRIORITIES, STATUS_CATEGORIES } from '$lib/api';
	import {
		AllProjectsTile,
		Avatar,
		Assignees,
		AvatarStack,
		Badge,
		BeeIcon,
		Button,
		Calendar,
		Card,
		Checkbox,
		ColorPicker,
		confirm,
		CountBadge,
		Countdown,
		DateField,
		DatePicker,
		DateRangeField,
		Dialog,
		Drawer,
		EmptyState,
		ErrorState,
		FilterChip,
		FormActions,
		IconButton,
		Input,
		Kbd,
		LabelChip,
		Logo,
		Menu,
		MenuCheckItem,
		MenuItem,
		MenuLabel,
		MenuSeparator,
		PageHeader,
		Popover,
		PriorityIcon,
		ProgressBar,
		ProjectMark,
		ProjectTile,
		SegmentedControl,
		Select,
		Skeleton,
		Slider,
		Spinner,
		StatusDot,
		Switch,
		TabPanel,
		Tabs,
		TaskRef,
		Textarea,
		TimeField,
		toast,
		Toolbar,
		Tooltip
	} from '$lib/components/ui';
	import {
		formatDate,
		formatDay,
		formatMoney,
		formatRelative,
		i18n,
		LOCALES,
		t,
		toDateString
	} from '$lib/i18n/index.svelte';
	import { theme } from '$lib/stores/theme.svelte';
	import { colorForId, SWATCHES } from '$lib/utils/color';
	import { colorName, PROJECT_COLORS } from '$lib/utils/projectColor';
	import Showcase from './Showcase.svelte';

	const users: User[] = [
		{ id: 1, name: 'Maja Honig', email: 'maja@example.org', avatar_url: null },
		{ id: 2, name: 'Willi Wachs', email: 'willi@example.org', avatar_url: null },
		{ id: 3, name: 'Flip Grashüpfer', email: 'flip@example.org', avatar_url: null },
		{ id: 4, name: 'Thekla Spinne', email: 'thekla@example.org', avatar_url: null },
		{ id: 5, name: 'Kurt', email: 'kurt@example.org', avatar_url: null },
		{ id: 6, name: 'Puck Fliege', email: 'puck@example.org', avatar_url: null }
	];
	const labels = [
		{ name: 'Elektrik', color: '#f97316' },
		{ name: 'Sanitär', color: '#0ea5e9' },
		{ name: 'Deko', color: '#ec4899' },
		{ name: 'Garten', color: '#2e9e62' }
	];
	const inDays = (n: number) => {
		const d = new Date();
		d.setDate(d.getDate() + n);
		return toDateString(d);
	};

	let day = $state('2027-06-12');
	let from = $state('2027-06-11');
	let until = $state('2027-06-14');
	let dialogOpen = $state(false);
	let drawerOpen = $state(false);
	let text = $state('Fliesen aussuchen');
	let notes = $state('Die Duschwanne liegt schon im Keller.\nMaße: 90 × 120 cm.');
	let assignee = $state<number | null>(2);
	let checked = $state(true);
	let zoom = $state(2);
	let notify = $state(true);
	let tab = $state<'open' | 'decided'>('open');
	let who = $state<'all' | 'mine' | 'nobody'>('mine');
	let onlyBlocked = $state(false);
	let confirmed = $state<boolean | null>(null);

	const colorTokens = [
		'canvas',
		'surface',
		'raised',
		'sunken',
		'line',
		'line-strong',
		'fg',
		'muted',
		'subtle',
		'accent',
		'accent-hover',
		'accent-soft',
		'accent-text',
		'danger',
		'success',
		'warning',
		'info'
	];
</script>

<svelte:head><title>Components · BeeProject</title></svelte:head>

<div class="mx-auto flex max-w-[110rem] flex-col gap-10 px-4 py-8 sm:px-8">
	<header class="flex flex-wrap items-center justify-between gap-4">
		<div class="flex items-center gap-4">
			<Logo size={56} />
			<div>
				<h1 class="text-2xl font-bold tracking-tight text-fg">BeeProject design system</h1>
				<p class="text-sm text-muted">
					Everything in <code class="font-mono text-xs">$lib/components/ui</code>, in both themes.
					<a href="/dev/markdown" class="text-accent-text underline">Markdown and its editor</a>
				</p>
			</div>
		</div>
		<div class="flex items-center gap-2">
			<SegmentedControl
				label="Language"
				value={i18n.locale}
				onchange={(v) => i18n.set(v)}
				options={LOCALES.map((l) => ({ value: l, label: l.toUpperCase() }))}
			/>
			<IconButton
				icon={theme.current === 'dark' ? Sun : Moon}
				label="Switch theme"
				variant="secondary"
				onclick={() => theme.toggle()}
			/>
		</div>
	</header>

	<Showcase title="Brand" note="Logo (task 5): the mark and the wordmark for each theme.">
		<Logo size={64} />
		<Logo variant="wordmark" size={48} />
		<ProjectTile project={{ id: 100, key: 'BAD', color: 'sky' }} size="lg" />
		<ProjectTile project={{ id: 106, key: 'FEST', color: 'lilac' }} />
		<ProjectTile project={{ id: 112, key: 'GAR', color: 'sage' }} size="sm" />
	</Showcase>

	<Showcase
		title="Colour"
		note="Semantic tokens from app.css: bg-surface, text-muted, border-line …"
	>
		<div class="grid w-full grid-cols-[repeat(auto-fill,minmax(7.5rem,1fr))] gap-3">
			{#each colorTokens as token (token)}
				<div class="flex flex-col gap-1.5">
					<div class="h-10 rounded-lg border border-line" style="background: var(--{token})"></div>
					<span class="font-mono text-[0.6875rem] text-muted">{token}</span>
				</div>
			{/each}
		</div>
	</Showcase>

	<Showcase
		title="Project colours"
		note="Ten pastels, stored as a key (utils/projectColor.ts). The tile, and ProjectMark as a dot, a chip and a tab."
	>
		<div class="grid w-full grid-cols-[repeat(auto-fill,minmax(10.5rem,1fr))] gap-3">
			{#each PROJECT_COLORS as color, i (color)}
				{const project = $derived({ id: i, key: 'BAD', color })}
				<div class="flex items-center gap-2.5">
					<ProjectTile {project} />
					<div class="flex flex-col gap-1">
						<span class="flex items-center gap-1.5 text-[0.8125rem] text-fg">
							<ProjectMark {project} />{colorName(color)}
						</span>
						<ProjectMark {project} as="chip" text="BAD-12" class="self-start" />
					</div>
				</div>
			{/each}
		</div>
		<div class="flex items-center gap-3 text-[0.8125rem] text-muted">
			{#each ['sm', 'md', 'lg'] as const as size (size)}
				<AllProjectsTile
					{size}
					projects={PROJECT_COLORS.slice(0, 4).map((color, id) => ({ id, color }))}
				/>
			{/each}
			AllProjectsTile
		</div>
		<!-- Beside the left edge that the subtasks of one task share. -->
		<div class="grid w-full gap-3 sm:grid-cols-3">
			{#each [{ color: 'sky', key: 'BAD', title: 'Fliesen aussuchen', family: null }, { color: 'lilac', key: 'FEST', title: 'Band anfragen', family: 1 }, { color: 'sage', key: 'GAR', title: 'Hochbeet bauen', family: 4 }] as c, i (c.key)}
				{const project = $derived({ id: i, key: c.key, color: c.color })}
				<div
					class="relative overflow-clip rounded-xl border border-line bg-surface px-3 pt-3 pb-2.5 shadow-xs"
				>
					<ProjectMark {project} as="tab" />
					{#if c.family !== null}
						<span
							class="absolute inset-y-0 left-0 w-[3px]"
							style="background: {colorForId(c.family)}"
							aria-hidden="true"
						></span>
					{/if}
					<ProjectMark {project} as="chip" text="{c.key}-{i + 7}" />
					<p class="mt-1 text-sm font-medium text-fg">{c.title}</p>
				</div>
			{/each}
		</div>
	</Showcase>

	<Showcase title="Type" note="Figtree for the interface, JetBrains Mono for refs and code.">
		<div class="flex w-full flex-col gap-2">
			<p class="text-2xl font-bold tracking-tight">Badezimmer renovieren</p>
			<p class="text-xl font-semibold tracking-tight">Was als Nächstes ansteht</p>
			<p class="text-base font-semibold">Steckdosen am Waschtisch verlegen lassen</p>
			<p class="text-sm">
				Body 14 px. Die Duschwanne liegt schon im Keller, es fehlen noch die Fugen.
			</p>
			<p class="text-[0.8125rem] text-muted">Muted 13 px for secondary lines and hints.</p>
			<p class="text-xs text-subtle">Subtle 12 px for meta data · 0123456789</p>
		</div>
	</Showcase>

	<Showcase title="Button">
		<Button variant="primary" icon={Plus}>New task</Button>
		<Button>Secondary</Button>
		<Button variant="ghost">Ghost</Button>
		<Button variant="danger" icon={Trash2}>Delete</Button>
		<Button variant="primary" loading>Saving</Button>
		<Button disabled>Disabled</Button>
		<Button size="sm" variant="primary">Small</Button>
		<Button size="sm">Small</Button>
		<Button size="lg" variant="primary">Large</Button>
		<Button href="/dev/components" variant="ghost">A link</Button>
	</Showcase>

	<Showcase
		title="IconButton"
		note="Always with a label: it is the accessible name and the tooltip."
	>
		<IconButton icon={Bell} label="Notifications" />
		<IconButton icon={Search} label="Search" shortcut="Mod K" />
		<IconButton icon={Pencil} label="Edit" variant="secondary" />
		<IconButton icon={Plus} label="Add" variant="primary" />
		<IconButton icon={Trash2} label="Delete" size="sm" />
		<IconButton icon={Ellipsis} label="More" size="lg" variant="secondary" />
		<IconButton icon={Bell} label="Loading" loading />
	</Showcase>

	<Showcase title="Input, Textarea, Select">
		<div class="grid w-full gap-4 sm:grid-cols-2">
			<Input label="Title" bind:value={text} />
			<Input label="E-mail" type="email" icon={Mail} placeholder="maja@example.org" optional />
			<Input label="Short key" value="B" error="2–6 characters, starting with a letter" />
			<Input label="Price" value="12,99" hint="Per piece, in the project's currency">
				{#snippet trailing()}<span class="text-xs">€</span>{/snippet}
			</Input>
			<Select
				label="Assignee"
				bind:value={assignee}
				placeholder="Nobody"
				items={users.slice(0, 4).map((u) => ({ value: u.id, label: u.name }))}
			>
				{#snippet item(it)}
					<Avatar user={users.find((u) => u.id === it.value)} size="xs" />
					<span class="truncate">{it.label}</span>
				{/snippet}
			</Select>
			<Select
				label="Priority"
				value={'high' as Priority}
				items={PRIORITIES.map((p) => ({ value: p, label: t(`priority.${p}`) }))}
			>
				{#snippet item(it)}
					<PriorityIcon priority={it.value} />
					<span>{it.label}</span>
				{/snippet}
			</Select>
			<Textarea label="Note" bind:value={notes} class="sm:col-span-2" />
			<Input label="Disabled" value="Cannot be changed" disabled />
			<Input label="Small" size="sm" placeholder="Filter…" icon={Search} />
		</div>
	</Showcase>

	<Showcase title="Checkbox, Switch, SegmentedControl">
		<Checkbox bind:checked label="Fugen ziehen" />
		<Checkbox checked={false} label="Abfluss anschließen" description="Wartet auf die Duschwanne" />
		<Checkbox indeterminate label="Mixed" />
		<Checkbox checked disabled label="Disabled" />
		<Switch bind:checked={notify} label="Show archived projects" />
		<Slider bind:value={zoom} min={1} max={5} step={0.01} label="Size" class="max-w-56" />
		<SegmentedControl
			label="Whose tasks"
			bind:value={who}
			options={[
				{ value: 'all', label: 'All' },
				{ value: 'mine', label: 'Mine' },
				{ value: 'nobody', label: 'Nobody' }
			]}
		/>
		<SegmentedControl
			label="Zoom"
			size="sm"
			value="months"
			options={[
				{ value: 'weeks', label: 'Weeks' },
				{ value: 'months', label: 'Months' },
				{ value: 'quarter', label: 'Quarter' }
			]}
		/>
	</Showcase>

	<Showcase
		title="Avatar, AvatarStack"
		note="Picture, or initials on a colour from the user id (D-14)."
	>
		{#each ['xs', 'sm', 'md', 'lg', 'xl'] as const as size (size)}
			<Avatar user={users[0]} {size} tooltip />
		{/each}
		<Avatar user={{ id: 9, name: 'With picture', avatar_url: '/icon-192.png' }} size="lg" tooltip />
		<Avatar user={null} size="md" tooltip />
		<AvatarStack {users} />
		<Assignees {users} tooltip />
		<AvatarStack users={users.slice(0, 3)} size="md" />
	</Showcase>

	<Showcase
		title="BeeIcon"
		note="The assistant's mark, in the style of the lucide icons beside it. The bee of the logo is Logo."
	>
		{#each [16, 17, 18, 21, 24] as size (size)}
			<span class="flex items-center gap-2 text-muted">
				<Search {size} aria-hidden="true" />
				<BeeIcon {size} aria-hidden="true" />
				<Bell {size} aria-hidden="true" />
				<span class="text-xs">{size}</span>
			</span>
		{/each}
	</Showcase>

	<Showcase title="PriorityIcon, StatusDot, TaskRef">
		{#each PRIORITIES as p (p)}
			<PriorityIcon priority={p} label />
		{/each}
		<div class="basis-full"></div>
		{#each STATUS_CATEGORIES as c (c)}
			<span class="inline-flex items-center gap-1.5 text-sm">
				<StatusDot category={c as StatusCategory} />
				{t(`category.${c}`)}
			</span>
		{/each}
		<StatusDot category="active" color="#8b5cf6" size={18} label="Custom colour" />
		<TaskRef ref="BAD-42" />
		<TaskRef ref="BAD-7" done />
		<TaskRef ref="FEST-3" href="/dev/components" />
	</Showcase>

	<Showcase title="ColorPicker" note="For labels and statuses: swatches and a free choice.">
		<ColorPicker label="Colour" value="#0ea5e9" />
		<ColorPicker label="Colour of the column" value="#f08a00">
			{#snippet icon()}<StatusDot category="active" color="#f08a00" size={18} />{/snippet}
		</ColorPicker>
	</Showcase>

	<Showcase title="Badge, LabelChip, Countdown, Kbd">
		<Badge>Neutral</Badge>
		<Badge tone="accent">Accent</Badge>
		<Badge tone="success" dot>Bought</Badge>
		<Badge tone="warning">Ordered</Badge>
		<Badge tone="danger">Overdue</Badge>
		<Badge tone="info" icon={Mail}>Quote requested</Badge>
		<Badge size="sm" tone="danger">Blocked</Badge>
		{#each labels as label (label.name)}
			<LabelChip {label} />
		{/each}
		<LabelChip label={labels[0]} size="sm" />
		<Countdown date={inDays(34)} />
		<Countdown date={inDays(3)} />
		<Countdown date={inDays(0)} />
		<Countdown date={inDays(-3)} />
		<Kbd keys="Mod K" />
		<Kbd keys="G B" />
	</Showcase>

	<Showcase title="Menu, Popover, Tooltip">
		<Menu>
			{#snippet trigger(props)}
				<Button {...props} iconRight={Ellipsis}>Menu</Button>
			{/snippet}
			<MenuLabel>Task</MenuLabel>
			<MenuItem icon={Pencil} shortcut="E">Edit</MenuItem>
			<MenuItem icon={Kanban} href="/dev/components">Open board</MenuItem>
			<MenuCheckItem bind:checked={onlyBlocked}>Only blocked</MenuCheckItem>
			<MenuSeparator />
			<MenuItem icon={Trash2} danger>Delete</MenuItem>
		</Menu>
		<Popover label="Colours" class="p-3">
			{#snippet trigger(props)}
				<Button {...props}>Popover</Button>
			{/snippet}
			<p class="mb-2 text-xs font-medium text-muted">Pick a colour</p>
			<div class="grid grid-cols-6 gap-1.5">
				{#each SWATCHES as color (color)}
					<button
						type="button"
						class="size-6 rounded-full"
						style="background: {color}"
						aria-label={color}
					></button>
				{/each}
			</div>
		</Popover>
		<Tooltip text="Blocked by BAD-1 Fliesen aussuchen">
			<Badge tone="danger">Hover me</Badge>
		</Tooltip>
		<Tooltip text="New task" shortcut="C" side="right">
			<Button variant="ghost">With shortcut</Button>
		</Tooltip>
	</Showcase>

	<Showcase
		title="DateField, DateRangeField, DatePicker, TimeField"
		note="The one date field. Type 24.12., 12/24, tomorrow, friday or +3; arrow down goes into the month. A time: 14, 14.30, 2 pm."
	>
		<div class="grid w-full gap-4 sm:grid-cols-2">
			<DateField
				label="Target date"
				bind:value={day}
				optional
				hint={formatDate(day || inDays(0), 'long')}
			/>
			<DateField label="No date yet" />
			<DateField label="Payment date" prefer="past" clearable={false} value={inDays(-2)} />
			<DateField label="With an error" value={inDays(9)} error="The hall is taken on that day" />
			<DateField label="Small" size="sm" value={inDays(30)} />
			<DateField label="Read-only" readonly value="2027-06-12" />
			<DateRangeField
				class="sm:col-span-2"
				bind:start={from}
				bind:end={until}
				startLabel="The barn is ours from"
				endLabel="Until"
				endOptional
			/>
			<DatePicker value={day} label="Due" onchange={(d) => (day = d)}>
				{#snippet trigger(props)}
					<Button {...props}>{day ? formatDate(day) : 'No date'}</Button>
				{/snippet}
			</DatePicker>
			<TimeField label="Time" value="14:00" optional />
		</div>
	</Showcase>

	<Showcase title="Calendar" note="A day from a month; usually in a Popover.">
		<div class="w-72"><Calendar bind:value={day} marked="2027-06-03" label="Due" /></div>
	</Showcase>

	<Showcase title="Tabs">
		<Tabs
			bind:value={tab}
			label="Decisions"
			class="w-full"
			tabs={[
				{ value: 'open', label: 'Open', icon: ListTodo, count: 3 },
				{ value: 'decided', label: 'Decided', count: 12 }
			]}
		>
			<TabPanel value="open">
				<p class="text-sm text-muted">Three decisions wait for you.</p>
			</TabPanel>
			<TabPanel value="decided"><p class="text-sm text-muted">The decision log.</p></TabPanel>
		</Tabs>
	</Showcase>

	<Showcase title="Dialog, Drawer, confirm, Toast" note="Overlays follow the page's theme.">
		<Button onclick={() => (dialogOpen = true)}>Open dialog</Button>
		<Button onclick={() => (drawerOpen = true)}>Open drawer</Button>
		<Button
			onclick={async () => {
				confirmed = await confirm({
					title: 'Delete “Fliesen aussuchen”?',
					body: 'Its two subtasks and all comments go with it.',
					confirmLabel: 'Delete',
					danger: true
				});
			}}
		>
			Confirm{confirmed === null ? '' : confirmed ? ' ✓' : ' ✗'}
		</Button>
		<Button
			onclick={() => toast.success('Task created', { description: 'BAD-43 is on the board.' })}
		>
			Success toast
		</Button>
		<Button
			onclick={() =>
				toast.info('Marked as done', { action: { label: t('common.undo'), run: () => {} } })}
		>
			Toast with undo
		</Button>
		<Button onclick={() => toast.error('The server could not be reached.')}>Error toast</Button>
	</Showcase>

	<Showcase title="Spinner, Skeleton, ProgressBar">
		<Spinner />
		<Spinner size={24} class="text-accent-text" />
		<div class="flex w-56 flex-col gap-2">
			<Skeleton class="h-4 w-40" />
			<Skeleton class="h-4 w-full" />
			<div class="flex items-center gap-2">
				<Skeleton circle class="size-8" />
				<Skeleton class="h-4 w-24" />
			</div>
		</div>
		<div class="flex w-48 flex-col gap-3">
			<ProgressBar value={3} max={5} label="3 of 5 subtasks done" />
			<ProgressBar value={5} max={5} label="5 of 5 subtasks done" />
			<ProgressBar value={0} max={4} />
		</div>
	</Showcase>

	<Showcase title="Card" note="How a task card could look, built only from the parts above.">
		<Card padding="sm" interactive class="w-72">
			<div class="flex items-center justify-between">
				<TaskRef ref="BAD-3" />
				<PriorityIcon priority="urgent" />
			</div>
			<p class="mt-1.5 text-sm leading-snug font-medium text-fg">
				Steckdosen am Waschtisch verlegen lassen
			</p>
			<div class="mt-2.5 flex flex-wrap gap-1">
				<LabelChip label={labels[0]} size="sm" />
				<Badge size="sm" tone="danger">{t('task.blocked')}</Badge>
			</div>
			<div class="mt-3 flex items-center gap-3">
				<ProgressBar value={1} max={3} class="flex-1" />
				<span class="text-xs text-subtle tabular">1/3</span>
				<span class="text-xs font-medium text-danger-text">{formatDay(inDays(-1))}</span>
				<Avatar user={users[1]} tooltip />
			</div>
		</Card>
		<Card class="w-72">
			<p class="text-xs font-medium text-muted">To buy next</p>
			<p class="mt-1 text-2xl font-bold tracking-tight text-fg tabular">
				{formatMoney(45980, 'EUR')}
			</p>
			<p class="mt-1 text-xs text-subtle">
				{formatDate(inDays(12), 'medium')} · {formatRelative(new Date(Date.now() - 5 * 60_000))}
			</p>
		</Card>
	</Showcase>

	<Showcase
		title="PageHeader, Toolbar, FilterChip, CountBadge"
		note="How a view starts: the title, how much there is, the actions, then one row of filters, 36 px high."
	>
		<PageHeader title="Up next" count="7 tasks" class="w-full !px-0 !pt-0">
			{#snippet actions()}
				<Button variant="primary" icon={Plus}>New task</Button>
			{/snippet}
			<Toolbar label="Filter tasks">
				<Input
					type="search"
					icon={Search}
					placeholder="Find a task"
					aria-label="Find"
					class="w-44"
				/>
				<FilterChip active={onlyBlocked} onclick={() => (onlyBlocked = !onlyBlocked)}>
					Blocked
				</FilterChip>
				<FilterChip active toggle={false} count={2}>Labels</FilterChip>
				{#snippet end()}
					<SegmentedControl
						label="Zoom"
						value="weeks"
						options={[
							{ value: 'weeks', label: 'Weeks' },
							{ value: 'months', label: 'Months' }
						]}
					/>
				{/snippet}
			</Toolbar>
		</PageHeader>
		<CountBadge count={3} />
		<CountBadge count={42} />
		<CountBadge count={120} />
		<CountBadge count={7} size="md" />
	</Showcase>

	<Showcase
		title="EmptyState, ErrorState"
		note="Nothing there: the bee and a way on. Something broke: the same sentence everywhere and “try again”."
	>
		<div class="grid w-full gap-4 md:grid-cols-2">
			<div class="rounded-xl border border-line">
				<EmptyState
					title="Alles erledigt!"
					description="Nichts wartet auf dich. Zeit für einen Kaffee, oder für die nächste Idee."
				>
					<Button variant="primary" icon={Plus}>Neue Aufgabe</Button>
				</EmptyState>
			</div>
			<div class="rounded-xl border border-line">
				<ErrorState error={new Error('offline')} onretry={() => {}} />
				<EmptyState size="sm" title="No match" description="Small variant.">
					<Button size="sm">Clear filters</Button>
				</EmptyState>
			</div>
		</div>
	</Showcase>

	<Showcase
		title="FormActions"
		note="Cancel, then the action, on the right: in every dialog and form. Here as a row in a card."
	>
		<div class="w-full rounded-lg bg-sunken/70 p-3">
			<FormActions submit="Save" onsubmit={() => {}} oncancel={() => {}}>
				<Button size="sm" variant="ghost" icon={Trash2}>Remove</Button>
			</FormActions>
		</div>
	</Showcase>
</div>

<Dialog
	bind:open={dialogOpen}
	title="New project"
	description="A place for everything around one undertaking."
>
	<div class="flex flex-col gap-4">
		<Input label="Name" placeholder="Bad renovieren, Hochzeit planen, …" />
		<Input label="Short key" value="BAD" class="max-w-40" inputClass="font-mono" />
		<Checkbox label="Invite the household" checked />
	</div>
	{#snippet footer()}
		<FormActions
			submit="Create project"
			onsubmit={() => (dialogOpen = false)}
			oncancel={() => (dialogOpen = false)}
		/>
	{/snippet}
</Dialog>

<Drawer bind:open={drawerOpen} label="Example panel">
	<div class="flex h-full flex-col">
		<header class="flex shrink-0 items-center justify-between border-b border-line px-6 pt-safe">
			<div class="flex h-14 items-center gap-3"><TaskRef ref="BAD-3" /></div>
			<Button variant="ghost" size="sm" onclick={() => (drawerOpen = false)}>Close</Button>
		</header>
		<div class="flex-1 overflow-y-auto p-6">
			<h2 class="text-xl font-semibold tracking-tight">Duschwanne einbauen</h2>
			<p class="mt-2 text-sm text-muted">
				The Drawer is the frame of the task panel: it slides in from the right and is full screen on
				a phone.
			</p>
		</div>
	</div>
</Drawer>
