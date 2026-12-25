import type { Attachment } from 'svelte/attachments';

/**
 * For what lies above everything and belongs to no dialog (toasts, the hint of a new version). An open dialog
 * takes the pointer events from the whole page, so such an element also needs `pointer-events-auto`; and
 * a tap on it is no tap outside the dialog, which would close it: the dialog listens on the document.
 */
export const aboveDialogs: Attachment<HTMLElement> = (el) => {
	const stop = (e: Event) => e.stopPropagation();
	el.addEventListener('pointerdown', stop);
	return () => el.removeEventListener('pointerdown', stop);
};
