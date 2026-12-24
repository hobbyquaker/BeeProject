/** Syntax highlighting, loaded only when a text has a code block with a language. */
import hljs from 'highlight.js/lib/core';
import bash from 'highlight.js/lib/languages/bash';
import cpp from 'highlight.js/lib/languages/cpp';
import css from 'highlight.js/lib/languages/css';
import diff from 'highlight.js/lib/languages/diff';
import go from 'highlight.js/lib/languages/go';
import ini from 'highlight.js/lib/languages/ini';
import javascript from 'highlight.js/lib/languages/javascript';
import json from 'highlight.js/lib/languages/json';
import markdown from 'highlight.js/lib/languages/markdown';
import python from 'highlight.js/lib/languages/python';
import sql from 'highlight.js/lib/languages/sql';
import typescript from 'highlight.js/lib/languages/typescript';
import xml from 'highlight.js/lib/languages/xml';
import yaml from 'highlight.js/lib/languages/yaml';
import { sanitize } from './render';

const languages = {
	bash,
	cpp,
	css,
	diff,
	go,
	ini,
	javascript,
	json,
	markdown,
	python,
	sql,
	typescript,
	xml,
	yaml
};
for (const [name, lang] of Object.entries(languages)) hljs.registerLanguage(name, lang);
hljs.registerAliases(['arduino', 'ino'], { languageName: 'cpp' });
hljs.registerAliases(['shell', 'console'], { languageName: 'bash' });

/** Longer blocks stay plain, so that a pasted log file does not freeze the page. */
const MAX_LENGTH = 50_000;

export function highlight(code: HTMLElement): void {
	const language = code.dataset.lang;
	const text = code.textContent ?? '';
	if (!language || text.length > MAX_LENGTH || !hljs.getLanguage(language)) return;
	const { value } = hljs.highlight(text, { language, ignoreIllegals: true });
	code.replaceChildren(sanitize(value));
}
