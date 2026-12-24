/**
 * Who a text mentions, by the server's rule (`internal/mentions`): an @ followed by a person's full
 * name, or by their first name if nobody else has it. What is styled as a mention here is exactly
 * what notifies someone there.
 */
export interface Person {
	id: number;
	name: string;
	avatar_url?: string | null;
}

export interface MentionName {
	/** Lower case, single spaces. */
	name: string;
	person: Person;
}

/** All names that can follow an @, longest first. */
export function mentionNames(people: readonly Person[]): MentionName[] {
	const full = new Map<string, Person>();
	const first = new Map<string, Person[]>();
	for (const person of people) {
		const words = person.name.toLowerCase().split(/\s+/).filter(Boolean);
		if (!words.length) continue;
		const key = words.join(' ');
		if (!full.has(key)) full.set(key, person);
		first.set(words[0], [...(first.get(words[0]) ?? []), person]);
	}
	const names = [...full].map(([name, person]) => ({ name, person }));
	for (const [name, persons] of first) {
		if (!full.has(name) && persons.length === 1) names.push({ name, person: persons[0] });
	}
	return names.sort((a, b) => b.name.length - a.name.length);
}

const WORD = /[\p{L}\p{N}\p{M}_]/u;

/** Whether an @ after this text can start a mention (not in an e-mail address or a path). */
export function startsMention(before: string): boolean {
	const last = [...before.slice(-2)].at(-1);
	return !last || (!WORD.test(last) && !'.+-/\\@'.includes(last));
}

/** The mention at the start of `text` (after the @): who it is and how long the name is. */
export function matchMention(
	text: string,
	names: readonly MentionName[]
): { person: Person; length: number } | null {
	for (const { name, person } of names) {
		const found = text.slice(0, name.length).replace(/[^\S\r\n]/g, ' ');
		if (found.toLowerCase() !== name) continue;
		const rest = text.slice(name.length);
		// The name goes on: @Olgas, @olga.meier, @Olga-Marie, olga@example.org.
		if (/^[.\-@]?[\p{L}\p{N}\p{M}_]/u.test(rest)) continue;
		return { person, length: name.length };
	}
	return null;
}

/** What the person is typing after an @, for the completion: `null` when no mention is being typed. */
export function mentionQuery(text: string, caret: number): { from: number; query: string } | null {
	const line = text.slice(text.lastIndexOf('\n', caret - 1) + 1, caret);
	const at = line.lastIndexOf('@');
	if (at < 0 || !startsMention(line.slice(0, at))) return null;
	const query = line.slice(at + 1);
	if (query.length > 40 || /^\s/.test(query)) return null;
	return { from: caret - query.length - 1, query };
}

/** People whose name (or any later part of it) starts with the query, best match first. */
export function matchPeople(people: readonly Person[], query: string, max = 6): Person[] {
	const q = query.toLowerCase();
	const rank = (p: Person) => {
		const name = p.name.toLowerCase();
		if (name.startsWith(q)) return 0;
		return name.split(/\s+/).some((w) => w.startsWith(q)) ? 1 : 2;
	};
	return people
		.map((person) => ({ person, rank: rank(person) }))
		.filter((x) => x.rank < 2)
		.sort((a, b) => a.rank - b.rank || a.person.name.localeCompare(b.person.name))
		.slice(0, max)
		.map((x) => x.person);
}
