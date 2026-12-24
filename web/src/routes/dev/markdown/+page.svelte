<script lang="ts">
	/**
	 * The markdown renderer and editor in both themes, without a backend (open /dev/markdown).
	 * Uploads are pretended: a file with "error" in its name fails, others take a moment.
	 * With a backend and signed in, `?project=1` (and `&task=2`) uploads for real.
	 */
	import { Moon, Sun } from '@lucide/svelte';
	import { page } from '$app/state';
	import {
		Button,
		Checkbox,
		Dialog,
		IconButton,
		SegmentedControl,
		toast
	} from '$lib/components/ui';
	import {
		createUploader,
		Markdown,
		MarkdownEditor,
		type LinkTarget,
		type UploadFn
	} from '$lib/features/markdown';
	import { i18n, LOCALES } from '$lib/i18n/index.svelte';
	import { theme } from '$lib/stores/theme.svelte';
	import Showcase from '../components/Showcase.svelte';
	import { NOTE, SAMPLE } from './sample';

	const people = [
		{ id: 1, name: 'Maja Honig' },
		{ id: 2, name: 'Willi Wachs' },
		{ id: 3, name: 'Flip Grashüpfer' },
		{ id: 4, name: 'Thekla Spinne' }
	];
	const projectKeys = ['BAD', 'GAR'];

	let text = $state(SAMPLE);
	let pageText = $state(SAMPLE);
	const changedLines = $derived.by(() => {
		const before = new Set(SAMPLE.split('\n'));
		return pageText.split('\n').filter((line) => !before.has(line)).length;
	});
	let draft = $state(
		'Morgen kommt der Container, siehe BAD-7.\n\n- [ ] Einfahrt frei machen\n- [ ] '
	);
	let comment = $state('');
	let inDialog = $state('');
	let uploading = $state(false);
	let failing = $state(false);
	let dialogOpen = $state(false);

	/** Pretended wiki pages for the `[[` completion. */
	const pages: LinkTarget[] = [
		{ title: 'Haus', href: '/wiki/haus' },
		{ title: 'Heizung entlüften', href: '/wiki/haus/heizung-entlueften', hint: 'Haus' },
		{ title: 'Garten (Plan 2027)', href: '/wiki/garten', hint: 'Draußen' },
		{ title: 'Fliesen abholen', href: '/t/BAD-3', hint: 'BAD-3', insert: 'BAD-3' }
	];
	const links = async (q: string): Promise<LinkTarget[]> => {
		await new Promise((done) => setTimeout(done, 120));
		return pages.filter((p) => p.title.toLowerCase().includes(q.toLowerCase()));
	};

	const query = page.url.searchParams;
	const pretend: UploadFn = async (file, signal) => {
		await new Promise((done) => setTimeout(done, 1500));
		signal?.throwIfAborted();
		if (failing || file.name.includes('error')) throw new Error('The server ran into a problem.');
		return file.type.startsWith('image/')
			? `![${file.name}](/og-image.png)`
			: `[${file.name}](/robots.txt)`;
	};
	const upload = query.has('project')
		? createUploader(Number(query.get('project')), Number(query.get('task')) || undefined)
		: pretend;
</script>

<svelte:head><title>Markdown · BeeProject</title></svelte:head>

<div class="mx-auto flex max-w-[110rem] flex-col gap-10 px-4 py-8 sm:px-8">
	<header class="flex flex-wrap items-center justify-between gap-4">
		<div>
			<h1 class="text-2xl font-bold tracking-tight text-fg">Markdown</h1>
			<p class="text-sm text-muted">
				<code class="font-mono text-xs">$lib/features/markdown</code>: the renderer and the editor.
				<a href="/dev/components" class="text-accent-text underline">Components</a>
			</p>
		</div>
		<div class="flex flex-wrap items-center gap-3">
			<Checkbox bind:checked={failing} label="Uploads fail" />
			<Button onclick={() => (dialogOpen = true)}>Editor in a dialog</Button>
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

	<Showcase
		title="MarkdownEditor: a whole page"
		note="Simple mode (WYSIWYG) or Markdown, bottom left. Below it: the markdown that is stored. Opening and closing a text changes nothing in it; an edit changes only its block."
	>
		<div class="flex w-full flex-col gap-4">
			<MarkdownEditor
				label="Wiki page"
				bind:value={pageText}
				{upload}
				{people}
				{links}
				rows={12}
				maxRows={30}
			/>
			<div class="min-w-0">
				<p class="mb-1.5 text-sm font-medium text-fg">
					Stored markdown
					<span class="font-normal text-muted">
						({pageText === SAMPLE ? 'unchanged, byte for byte' : `${changedLines} lines differ`})
					</span>
				</p>
				<pre
					data-testid="stored"
					class="max-h-56 overflow-auto rounded-lg border border-line bg-sunken p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap text-muted">{pageText}</pre>
			</div>
		</div>
	</Showcase>

	<Showcase title="MarkdownEditor" note="Description of a task: label, pictures, mentions (@).">
		<MarkdownEditor
			class="w-full"
			label="Description"
			bind:value={draft}
			{upload}
			{people}
			onsubmit={() => toast.success('Submitted')}
		/>
	</Showcase>

	<Showcase title="MarkdownEditor as a comment box" note="Few rows, own buttons, Ctrl+Enter sends.">
		<MarkdownEditor
			class="w-full"
			bind:value={comment}
			bind:uploading
			{upload}
			{people}
			rows={2}
			placeholder="Write a comment …"
			aria-label="Comment"
			onsubmit={(v) => toast.info(v)}
			oncancel={() => (comment = '')}
		>
			{#snippet actions()}
				<Button size="sm" variant="primary" disabled={!comment.trim() || uploading}>Send</Button>
			{/snippet}
		</MarkdownEditor>
	</Showcase>

	<Showcase title="Markdown" note="Checkboxes are clickable because onchange is given.">
		<div class="w-full rounded-xl border border-line bg-surface p-4 sm:p-8">
			<Markdown source={text} onchange={(v) => (text = v)} {people} {projectKeys} />
		</div>
	</Showcase>

	<Showcase title="Markdown, small" note="size=“sm” for comments and notes in lists.">
		<Markdown size="sm" {people} {projectKeys} source={NOTE} />
	</Showcase>
</div>

<Dialog bind:open={dialogOpen} title="New task" size="lg">
	<MarkdownEditor
		label="Description"
		bind:value={inDialog}
		{upload}
		{people}
		rows={3}
		oncancel={() => toast.info('Cancelled, the dialog stays open')}
	/>
</Dialog>
