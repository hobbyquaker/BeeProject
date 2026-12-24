/**
 * The address book has no live event of its own: whoever changes it past the book's own forms (the
 * assistant's cards) says so here, and an open book loads again.
 */
const listeners = new Set<() => void>();

export function addressBookChanged(): void {
	for (const f of listeners) f();
}
export function onAddressBookChanged(f: () => void): () => void {
	listeners.add(f);
	return () => listeners.delete(f);
}
