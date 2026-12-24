import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { flushSync } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

import { ApiError, api } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects, tasks } from '$lib/stores';
import { goto, setUrl } from '../../../test/app-mocks';
import { createUploader } from './upload';
import Markdown from './Markdown.svelte';
import MarkdownEditor from './MarkdownEditor.svelte';
import { editorMode } from './mode.svelte';

beforeEach(() => {
	i18n.set('en');
	// These are the tests of the Markdown mode; the simple mode has its own below.
	editorMode.set('markdown');
});

const png = (name: string) => new File(['x'], name, { type: 'image/png' });
const field = () => screen.getByRole<HTMLTextAreaElement>('textbox');
const paste = (files: File[], text = '') =>
	fireEvent.paste(field(), { clipboardData: { files, getData: () => text } });

describe('Markdown', () => {
	it('flips boxes at once and hands over each new text', async () => {
		const onchange = vi.fn();
		render(Markdown, { source: '- [ ] a\n- [ ] b', onchange });
		const [a, b] = screen.getAllByRole('checkbox');
		await userEvent.click(a);
		await userEvent.click(b);
		expect(onchange.mock.calls).toEqual([['- [x] a\n- [ ] b'], ['- [x] a\n- [x] b']]);
		expect(a).toBeInTheDocument(); // not built again
	});

	it('flips the box back when saving fails', async () => {
		const onchange = () => Promise.reject(new Error('no'));
		render(Markdown, { source: '- [ ] a', onchange });
		await userEvent.click(screen.getByRole('checkbox', { name: 'a' }));
		await waitFor(() => expect(screen.getByRole('checkbox')).not.toBeChecked());
	});

	it('follows the source', async () => {
		const { rerender } = render(Markdown, { source: 'one' });
		await rerender({ source: '**two**' });
		expect(screen.getByText('two').tagName).toBe('STRONG');
	});
});

describe('a text whose surroundings change', () => {
	const source = [
		'See XYZ-3 and BAD-1, says @Olga.',
		'| a | b |\n|---|---|\n| XYZ-3 | 2 |',
		'- [ ] BAD-1',
		'```\ncode\n```',
		'![one](/1.png)\n\n![two](/2.png)'
	].join('\n\n');
	const project = (id: number, key: string, members: string[] = []) =>
		({
			id,
			key,
			name: key,
			archived: false,
			role: 'owner',
			statuses: [],
			labels: [],
			members: members.map((name, i) => ({ role: 'member', user: { id: i + 1, name } }))
		}) as never;
	const nodes = (root: Element) => {
		const all: Node[] = [];
		const walk = document.createTreeWalker(root);
		while (walk.nextNode()) all.push(walk.currentNode);
		return all;
	};
	beforeEach(() => {
		setUrl('/', {}, '/(app)');
		projects.reset();
		currentProject.clear();
		projects.upsert(project(1, 'BAD'));
	});

	it('keeps every node when projects, people or tasks change without an effect on it', async () => {
		const { container, rerender } = render(Markdown, { source, onchange: () => {} });
		const root = container.querySelector('.md')!;
		const before = nodes(root);
		const same = () => {
			flushSync();
			const now = nodes(root);
			return now.length === before.length && now.every((node, i) => node === before[i]);
		};
		projects.upsert(project(2, 'NEW'));
		expect(same()).toBe(true);
		vi.spyOn(api.projects, 'list').mockResolvedValue([project(1, 'BAD'), project(3, 'OLD')]);
		await projects.load(true);
		expect(same()).toBe(true);
		vi.spyOn(api.projects, 'get').mockResolvedValue(project(1, 'BAD', ['Jonas']));
		await currentProject.load('BAD');
		expect(same()).toBe(true);
		vi.mocked(api.projects.get).mockResolvedValue(project(1, 'BAD', ['Jonas', 'Maja']));
		await currentProject.refresh();
		expect(same()).toBe(true);
		tasks.set({ id: 1, ref: 'BAD-1', project_id: 1, title: 'New title' } as never);
		expect(same()).toBe(true);
		await rerender({ people: [{ id: 9, name: 'Somebody Else' }] });
		expect(same()).toBe(true);
	});

	it('makes new refs and mentions work and keeps focus, scroll position and lightbox', async () => {
		const { container } = render(Markdown, { source, onchange: () => {} });
		const box = screen.getByRole('checkbox');
		const frame = container.querySelector('.md-scroll')!;
		box.focus();
		frame.scrollLeft = 40;
		projects.upsert(project(2, 'XYZ'));
		vi.spyOn(api.projects, 'get').mockResolvedValue(project(1, 'BAD', ['Olga']));
		await currentProject.load('BAD');
		flushSync();
		expect(screen.getAllByRole('link', { name: 'XYZ-3' })).toHaveLength(2);
		expect(container.querySelector('.md-mention')).toHaveTextContent('@Olga');
		expect(box).toHaveFocus();
		expect(container.querySelector('.md-scroll')).toBe(frame);
		expect(frame.scrollLeft).toBe(40);

		await userEvent.click(screen.getByRole('button', { name: /two/ }));
		const dialog = await screen.findByRole('dialog', { name: 'two' });
		projects.remove(2);
		flushSync();
		expect(screen.queryByText('XYZ-3', { selector: 'a' })).toBeNull();
		expect(screen.getByRole('dialog', { name: 'two' })).toBe(dialog);
	});
});

describe('task refs', () => {
	it('open the task panel inside a project and lead to the task elsewhere', async () => {
		setUrl('/p/BAD/board', { key: 'BAD' }, '/(app)/p/[key]/board');
		const { unmount } = render(Markdown, { source: 'BAD-7', projectKeys: ['BAD'] });
		const link = screen.getByRole('link', { name: 'BAD-7' });
		expect(link).toHaveAttribute('href', '/p/BAD/board?task=BAD-7');
		await userEvent.click(link);
		expect(goto).toHaveBeenCalledWith('/p/BAD/board?task=BAD-7', expect.anything());
		unmount();
		setUrl('/', {}, '/(app)');
		render(Markdown, { source: 'BAD-7', projectKeys: ['BAD'] });
		expect(screen.getByRole('link')).toHaveAttribute('href', '/t/BAD-7');
	});
});

describe('MarkdownEditor', () => {
	it('uploads several files, keeps their order and what is typed meanwhile', async () => {
		const done: Record<string, (md: string) => void> = {};
		const upload = vi.fn((f: File) => new Promise<string>((ok) => (done[f.name] = ok)));
		render(MarkdownEditor, { value: 'Text', upload });
		await paste([png('a.png'), png('b.png')]);
		expect(field().value).toContain('![Uploading a.png …]()\n![Uploading b.png …]()');
		done['b.png']('![b](/2)');
		await waitFor(() => expect(field().value).toContain('![b](/2)'));
		await userEvent.type(field(), 'more');
		done['a.png']('![a](/1)');
		await waitFor(() => expect(field().value).toBe('Text\n\n![a](/1)\n![b](/2)\nmore'));
	});

	it('shows a failed upload with retry and takes the placeholder away', async () => {
		const upload = vi
			.fn()
			.mockRejectedValueOnce(new ApiError(413, 'too_large', 'x'))
			.mockResolvedValueOnce('![a](/1)');
		render(MarkdownEditor, { value: '', upload });
		await paste([png('a.png')]);
		expect(await screen.findByRole('alert')).toHaveTextContent('The file is too large.');
		expect(field().value).toBe('');
		await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
		await waitFor(() => expect(field().value).toBe('![a](/1)\n'));
		expect(screen.queryByRole('alert')).toBeNull();
	});

	it('Ctrl+Enter submits, but not during an upload; Escape cancels', async () => {
		const onsubmit = vi.fn();
		const oncancel = vi.fn();
		let done = (_: string) => {};
		const upload = () => new Promise<string>((ok) => (done = ok));
		render(MarkdownEditor, { value: 'x', upload, onsubmit, oncancel });
		field().focus();
		await userEvent.keyboard('{Control>}{Enter}{/Control}');
		expect(onsubmit).toHaveBeenCalledExactlyOnceWith('x');
		await paste([png('a.png')]);
		await userEvent.keyboard('{Control>}{Enter}{/Control}');
		expect(onsubmit).toHaveBeenCalledTimes(1);
		expect(screen.getByText(/still uploading/)).toBeInTheDocument();
		done('![a](/1)');
		await userEvent.keyboard('{Escape}');
		expect(oncancel).toHaveBeenCalledOnce();
	});

	it('leaves the caret alone when something around the text changes', async () => {
		const props = { value: 'One two', autofocus: true, people: [{ id: 1, name: 'Maja' }] };
		const { rerender } = render(MarkdownEditor, props);
		flushSync();
		expect(field()).toHaveFocus();
		expect(field().selectionStart).toBe(7);
		field().setSelectionRange(3, 3);
		await rerender({ ...props, people: [{ id: 2, name: 'Olga' }] });
		flushSync();
		expect(field().selectionStart).toBe(3);
	});

	it('completes a name with the keyboard', async () => {
		render(MarkdownEditor, { value: '', people: [{ id: 1, name: 'Maja Honig' }] });
		await userEvent.type(field(), 'Hi @ho');
		expect(screen.getByRole('option')).toHaveTextContent('Maja Honig');
		await userEvent.keyboard('{Enter}');
		expect(field().value).toBe('Hi @Maja Honig ');
		expect(screen.queryByRole('option')).toBeNull();
	});
});

describe('createUploader', () => {
	const attachment = { filename: 'a]b.png', url: '/api/v1/attachments/1/raw', is_image: true };
	it('returns markdown that survives odd file names', async () => {
		vi.spyOn(api.attachments, 'upload').mockResolvedValue(attachment as never);
		expect(await createUploader(1)(png('a]b.png'))).toBe('![a\\]b](/api/v1/attachments/1/raw)');
	});
	it('explains in plain words that only pictures fit', async () => {
		vi.spyOn(api.attachments, 'upload').mockRejectedValue(new ApiError(422, 'validation', 'x'));
		await expect(createUploader(1)(png('a.pdf'))).rejects.toThrow(/Only pictures/);
	});
});

describe('MarkdownEditor, simple mode', () => {
	beforeEach(() => editorMode.set('simple'));

	it('opens a text without touching it and remembers the other mode', async () => {
		const text = '# Titel\n\n* eins\n* zwei\n\n[^1]: Fußnote\n';
		let value = text;
		render(MarkdownEditor, {
			get value() {
				return value;
			},
			set value(v: string) {
				value = v;
			},
			label: 'Description'
		});
		const box = await screen.findByRole('textbox', { name: 'Description' });
		expect(box.tagName).toBe('DIV');
		expect(box.querySelector('h1')?.textContent).toBe('Titel');
		expect(box.querySelectorAll('li')).toHaveLength(2);
		expect(value).toBe(text);

		expect(screen.getByRole('button', { name: /Editor: Simple/ })).toBeInTheDocument();
		editorMode.set('markdown');
		await waitFor(() => expect(screen.getByRole('textbox').tagName).toBe('TEXTAREA'));
		expect(screen.getByRole<HTMLTextAreaElement>('textbox').value).toBe(text);
		expect(localStorage.getItem('bee.editor')).toBe('markdown');
		expect(value).toBe(text);
	});
});
