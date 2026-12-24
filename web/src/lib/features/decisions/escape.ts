import type { Attachment } from 'svelte/attachments';

/**
 * Keys of a form that must not reach the panel or dialog around it: Escape leaves the form,
 * Ctrl/Cmd+Enter sends it. Bound to the element itself, because dialogs listen on the document.
 */
export function formKeys(on: {
	escape?: () => void;
	submit?: () => void;
}): Attachment<HTMLElement> {
	return (el) => {
		const onkeydown = (e: KeyboardEvent) => {
			if (e.isComposing || e.defaultPrevented) return;
			const run =
				e.key === 'Escape'
					? on.escape
					: e.key === 'Enter' && (e.ctrlKey || e.metaKey)
						? on.submit
						: undefined;
			if (!run) return;
			e.preventDefault();
			e.stopPropagation();
			run();
		};
		el.addEventListener('keydown', onkeydown);
		return () => el.removeEventListener('keydown', onkeydown);
	};
}
