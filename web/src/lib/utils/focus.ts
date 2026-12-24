/** What the Tab key reaches inside an element, in order; nothing hidden. */
export function tabbable(root: HTMLElement): HTMLElement[] {
	return [
		...root.querySelectorAll<HTMLElement>(
			'a[href], button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), summary, [contenteditable="true"], [tabindex="0"]'
		)
	].filter((el) => el.tabIndex >= 0 && el.getClientRects().length > 0);
}

/** Tab goes round inside `root`: call it with every key; true when it moved the focus. */
export function loopTab(e: KeyboardEvent, root: HTMLElement): boolean {
	if (e.key !== 'Tab' || e.defaultPrevented) return false;
	const list = tabbable(root);
	const [edge, goal] = e.shiftKey ? [list[0], list.at(-1)] : [list.at(-1), list[0]];
	const at = document.activeElement;
	if (at !== edge && !(e.shiftKey && at === root)) return false;
	e.preventDefault();
	goal?.focus();
	return true;
}
