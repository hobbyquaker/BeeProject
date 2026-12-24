/** Helpers around projects and task refs. */

export const PROJECT_KEY_PATTERN = /^[A-Z][A-Z0-9]{1,5}$/;
export const TASK_REF_PATTERN = /^([A-Z][A-Z0-9]{1,5})-(\d+)$/;

export function isValidProjectKey(key: string): boolean {
	return PROJECT_KEY_PATTERN.test(key);
}

/** Suggest a key from a name: "Badezimmer renovieren" → "BR", "Garten" → "GAR". */
export function suggestProjectKey(name: string): string {
	const words = name
		.normalize('NFKD')
		.replace(/[\u0300-\u036f]/g, '')
		.toUpperCase()
		.split(/[^A-Z0-9]+/)
		.filter(Boolean);
	if (words.length === 0) return '';
	let key =
		words.length === 1
			? words[0].slice(0, 3)
			: words
					.map((w) => w[0])
					.join('')
					.slice(0, 4);
	key = key.replace(/^[0-9]+/, '');
	if (key.length < 2) key = (words.join('').replace(/^[0-9]+/, '') + 'X').slice(0, 2);
	return key;
}

/** Split "BEE-42" into its project key and number, or `null`. */
export function parseTaskRef(ref: string): { key: string; number: number } | null {
	const m = TASK_REF_PATTERN.exec(ref.trim().toUpperCase());
	return m ? { key: m[1], number: Number(m[2]) } : null;
}
