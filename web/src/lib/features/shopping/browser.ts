/** The two things the shopping views need from the browser: tabs and the clipboard. */

/** Open each link in a tab of its own; returns how many the pop-up blocker held back. */
export function openTabs(urls: readonly string[]): number {
	let blocked = 0;
	for (const url of urls) {
		// With `noopener` the result is always null, and a blocked tab would go unnoticed.
		const w = window.open('about:blank', '_blank');
		if (!w) {
			blocked++;
			continue;
		}
		w.opener = null;
		w.location.replace(url);
	}
	return blocked;
}

/** Copy a text; also works over plain http, where `navigator.clipboard` does not exist. */
export async function copyText(text: string): Promise<boolean> {
	try {
		if (navigator.clipboard) {
			await navigator.clipboard.writeText(text);
			return true;
		}
	} catch {
		// not allowed: try the old way
	}
	const area = document.createElement('textarea');
	area.value = text;
	area.style.position = 'fixed';
	area.style.opacity = '0';
	const focused = document.activeElement as HTMLElement | null;
	document.body.append(area);
	area.select();
	try {
		return document.execCommand('copy');
	} catch {
		return false;
	} finally {
		area.remove();
		focused?.focus();
	}
}
