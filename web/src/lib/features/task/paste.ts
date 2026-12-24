/** A pasted list becomes one entry per line, without its bullets, numbers and boxes. */
export function pastedLines(text: string, max = 50): string[] {
	return text
		.split(/\r?\n/)
		.map((line) => line.replace(/^\s*(?:[-*•]\s+|\d+[.)]\s+)?(?:\[[ xX]\]\s*)?/, '').trim())
		.filter(Boolean)
		.slice(0, max);
}
