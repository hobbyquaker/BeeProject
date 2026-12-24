/**
 * Reads the document the server has at `/licenses.txt`, so the page can fold it. It is written by
 * `internal/licenses/generate`; its form: a section starts with a line of `=`, names its
 * components, each with the address of its source below, then the licence, a line of `-`, the text.
 */
export interface LicenseEntry {
	parts: { name: string; source: string | null }[];
	license: string;
	text: string;
}

const SECTION = '\n' + '='.repeat(80) + '\n';
const TEXT = '\n' + '-'.repeat(80) + '\n';

/** Null when it is something else, e.g. the page a proxy sent instead. */
export function parseLicenses(document: string): LicenseEntry[] | null {
	const [, ...sections] = document.replaceAll('\r\n', '\n').split(SECTION);
	const entries: LicenseEntry[] = [];
	for (const section of sections) {
		const at = section.indexOf(TEXT);
		const head = section.slice(0, Math.max(at, 0)).split('\n');
		const license = head.pop()?.match(/^Licence: (.+)$/)?.[1];
		if (!license) return null;
		const parts: LicenseEntry['parts'] = [];
		for (const line of head) {
			const source = line.match(/^ {4}(https:\/\/\S+)$/)?.[1];
			if (source && parts.length) parts[parts.length - 1].source = source;
			else parts.push({ name: line, source: null });
		}
		entries.push({
			parts,
			license,
			text: section.slice(at + TEXT.length).replace(/^\n+|\n+$/g, '')
		});
	}
	return entries.length ? entries : null;
}
