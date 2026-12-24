/** Where a character of a textarea is on the screen, relative to the textarea's top left corner. */
const COPIED = [
	'boxSizing',
	'width',
	'paddingTop',
	'paddingRight',
	'paddingBottom',
	'paddingLeft',
	'borderTopWidth',
	'borderRightWidth',
	'borderBottomWidth',
	'borderLeftWidth',
	'fontFamily',
	'fontSize',
	'fontWeight',
	'fontStyle',
	'letterSpacing',
	'lineHeight',
	'tabSize'
] as const;

export function caretRect(el: HTMLTextAreaElement, pos: number) {
	const style = getComputedStyle(el);
	const mirror = document.createElement('div');
	for (const key of COPIED) mirror.style[key] = style[key];
	Object.assign(mirror.style, {
		position: 'absolute',
		visibility: 'hidden',
		whiteSpace: 'pre-wrap',
		overflowWrap: 'break-word',
		borderStyle: 'solid',
		top: '0',
		left: '-9999px'
	});
	mirror.textContent = el.value.slice(0, pos);
	const mark = document.createElement('span');
	mark.textContent = el.value.slice(pos, pos + 1) || '.';
	mirror.append(mark);
	document.body.append(mirror);
	const rect = {
		left: mark.offsetLeft - el.scrollLeft,
		top: mark.offsetTop - el.scrollTop,
		height: parseFloat(style.lineHeight) || 20
	};
	mirror.remove();
	return rect;
}
