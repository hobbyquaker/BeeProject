/** The headings of a page: anchors to link to, and the table of contents. */

export interface Heading {
	id: string;
	text: string;
	/** 0 for the highest level the page uses. */
	depth: number;
}

export function slug(text: string): string {
	return (
		text
			.toLowerCase()
			.replace(/ä/g, 'ae')
			.replace(/ö/g, 'oe')
			.replace(/ü/g, 'ue')
			.replace(/ß/g, 'ss')
			.normalize('NFD')
			.replace(/\p{M}/gu, '')
			.replace(/[^\p{L}\p{N}]+/gu, '-')
			.replace(/^-+|-+$/g, '') || 'abschnitt'
	);
}

/** Name the headings in a rendered text and list them. Doing it twice changes nothing. */
export function outline(root: HTMLElement, prefix = ''): Heading[] {
	const found = [...root.querySelectorAll<HTMLElement>('.md > :is(h1, h2, h3, h4, h5, h6)')].filter(
		(h) => h.textContent?.trim()
	);
	const top = Math.min(...found.map((h) => Number(h.tagName[1])));
	const taken = new Set<string>();
	return found.map((h) => {
		const text = h.textContent!.trim();
		const name = prefix + slug(text);
		let id = name;
		for (let n = 2; taken.has(id); n++) id = `${name}-${n}`;
		taken.add(id);
		if (h.id !== id) h.id = id;
		return { id, text, depth: Number(h.tagName[1]) - top };
	});
}
