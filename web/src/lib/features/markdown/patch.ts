/**
 * Puts rendered markdown on the page and later changes only what is different.
 *
 * A text is rendered again for many reasons that alter little or nothing of it: a project appears
 * (its refs become links), a member joins, the address in the links changes, a box is ticked. New
 * nodes would cost the reader the keyboard focus, the place in a wide table or a long line of code,
 * and what is selected.
 *
 * The nodes on the page are not only ours: tables get a tab stop, code gets colours, the wiki names
 * its headings. So the new rendering is not compared with the page but with a copy of the last one
 * (`base`), and each difference is carried over to the page.
 */

/** Whole or not at all: script has changed what is inside, or it belongs to one picture. */
const ATOMIC = '.md-code, .md-image, img';

const isElement = (node: Node): node is Element => node.nodeType === Node.ELEMENT_NODE;
const isText = (node: Node) => node.nodeType === Node.TEXT_NODE;

function canBecome(a: Node, b: Node): boolean {
	return (
		isElement(a) &&
		isElement(b) &&
		a.nodeName === b.nodeName &&
		!a.matches(ATOMIC) &&
		!b.matches(ATOMIC)
	);
}

export class RenderedView {
	/** The last rendering as it came, in a document of its own so that it loads no pictures. */
	#base: HTMLElement;
	/** From a node in `#base` to the one on the page. */
	#live = new WeakMap<Node, Node>();
	/** From a node on the page to what has taken its place there. */
	#swapped = new WeakMap<Node, Node>();
	#changed = false;

	/** `enhance` gets every piece that is new, before it is on the page. */
	constructor(
		readonly root: HTMLElement,
		private enhance: (content: DocumentFragment) => void = () => {}
	) {
		this.#base = document.implementation.createHTMLDocument('').createElement('div');
		this.#live.set(this.#base, root);
		root.replaceChildren();
	}

	/** Show this rendering. Returns whether anything on the page had to change. */
	update(content: DocumentFragment): boolean {
		this.#changed = false;
		const next = this.#base.ownerDocument.importNode(content, true);
		const restore = keepSelection(this.root);
		this.#run(this.#base, [...this.#base.childNodes], [...next.childNodes], null);
		// A click moves the box, not its attribute.
		for (const box of this.#base.querySelectorAll('input')) {
			const live = this.#at(box) as HTMLInputElement;
			if (live.checked !== box.defaultChecked) live.checked = box.defaultChecked;
		}
		if (this.#changed) restore();
		return this.#changed;
	}

	/** Replace a node on the page by something else for good (the note for a broken picture). */
	swap(live: ChildNode, by: ChildNode) {
		live.replaceWith(by);
		this.#swapped.set(live, by);
	}

	#at(base: Node): Node {
		const live = this.#live.get(base)!;
		return this.#swapped.get(live) ?? live;
	}

	/** Same words in the same kind of element: at most links and attributes differ. */
	#keep(a: Node, b: Node): boolean {
		if (a.isEqualNode(b)) return true;
		if (!canBecome(a, b) || a.textContent !== b.textContent) return false;
		this.#patch(a as Element, b as Element);
		return true;
	}

	#patch(a: Element, b: Element) {
		const live = this.#at(a) as Element;
		for (const name of new Set([...a.getAttributeNames(), ...b.getAttributeNames()])) {
			const value = b.getAttribute(name);
			if (a.getAttribute(name) === value) continue;
			this.#changed = true;
			if (name === 'class') {
				// Others add classes of their own.
				live.classList.remove(...a.classList);
				live.classList.add(...b.classList);
				if (!live.classList.length) live.removeAttribute('class');
			} else if (value === null) live.removeAttribute(name);
			else live.setAttribute(name, value);
			if (value === null) a.removeAttribute(name);
			else a.setAttribute(name, value);
		}
		this.#run(a, [...a.childNodes], [...b.childNodes], null);
	}

	/** Turn the children `a` of `parent`, which follow `prev`, into `b`. */
	#run(parent: Element, a: Node[], b: Node[], prev: Node | null) {
		let from = 0;
		while (from < a.length && from < b.length && this.#keep(a[from], b[from])) prev = a[from++];
		let end = 0;
		while (
			end < a.length - from &&
			end < b.length - from &&
			this.#keep(a[a.length - 1 - end], b[b.length - 1 - end])
		)
			end++;
		a = a.slice(from, a.length - end);
		b = b.slice(from, b.length - end);
		if (!a.length && !b.length) return;

		// Something in the middle that is still there?
		const words = b.map((node) => (isElement(node) ? node.textContent : ''));
		for (let i = 0; i < a.length; i++) {
			const text = isElement(a[i]) ? a[i].textContent : '';
			if (!text) continue;
			for (let j = words.indexOf(text); j >= 0; j = words.indexOf(text, j + 1)) {
				if (!this.#keep(a[i], b[j])) continue;
				this.#run(parent, a.slice(0, i), b.slice(0, j), prev);
				this.#run(parent, a.slice(i + 1), b.slice(j + 1), a[i]);
				return;
			}
		}

		// The same structure with other words, like a cell of a table that was edited.
		if (
			a.length === b.length &&
			a.every((x, i) => canBecome(x, b[i]) || (isText(x) && isText(b[i])))
		) {
			a.forEach((x, i) => {
				if (isElement(x)) {
					this.#patch(x, b[i] as Element);
					prev = x;
				} else {
					if (!x.isEqualNode(b[i])) this.#replace(parent, [x], [b[i]], prev);
					prev = x.parentNode ? x : b[i];
				}
			});
			return;
		}
		this.#replace(parent, a, b, prev);
	}

	#replace(parent: Element, a: Node[], b: Node[], prev: Node | null) {
		this.#changed = true;
		for (const node of a) {
			(this.#at(node) as ChildNode).remove();
			(node as ChildNode).remove();
		}
		const fresh = document.createDocumentFragment();
		const after = prev ? prev.nextSibling : parent.firstChild;
		for (const node of b) {
			const live = document.importNode(node, true);
			this.#link(node, live);
			fresh.append(live);
			parent.insertBefore(node, after);
		}
		this.enhance(fresh);
		const page = this.#at(parent);
		page.insertBefore(fresh, prev ? this.#at(prev).nextSibling : page.firstChild);
	}

	#link(base: Node, live: Node) {
		this.#live.set(base, live);
		base.childNodes.forEach((child, i) => this.#link(child, live.childNodes[i]));
	}
}

/** Where a selection is, counted in letters: to select the same words again if their nodes are gone. */
function keepSelection(root: HTMLElement): () => void {
	const selection = document.getSelection();
	const { anchorNode, anchorOffset, focusNode, focusOffset } = selection ?? {};
	if (!selection || !anchorNode || !focusNode) return () => {};
	if (!root.contains(anchorNode) || !root.contains(focusNode)) return () => {};
	const letters = (node: Node, offset: number) => {
		const range = document.createRange();
		range.setStart(root, 0);
		range.setEnd(node, offset);
		return range.toString().length;
	};
	const text = root.textContent;
	const start = letters(anchorNode, anchorOffset!);
	const end = letters(focusNode, focusOffset!);
	return () => {
		if (selection.anchorNode === anchorNode && selection.focusNode === focusNode) return;
		if (root.textContent !== text) return;
		const [from, to] = [place(root, start), place(root, end)];
		if (from && to) selection.setBaseAndExtent(...from, ...to);
	};
}

function place(root: HTMLElement, letters: number): [Node, number] | null {
	const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
	while (walk.nextNode()) {
		const { length } = walk.currentNode as Text;
		if (letters <= length) return [walk.currentNode, letters];
		letters -= length;
	}
	return null;
}
