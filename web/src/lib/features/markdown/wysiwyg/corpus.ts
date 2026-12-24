/**
 * Documents for the round-trip tests of the WYSIWYG mode: what people write, what other tools
 * write, and what tries to break things. Every one of them must come back byte-identical when it is
 * only opened, and equivalent when it is serialised afresh or opened as a frozen block.
 */

/** Hostile input (task 11): must stay harmless in the renderer and in the WYSIWYG editor. */
export const HOSTILE = [
	'<script>alert(1)</script>',
	'<img src=x onerror=alert(1)>',
	'<svg onload=alert(1)><animate onbegin=alert(1)></svg>',
	'<iframe srcdoc="<script>alert(1)</script>"></iframe>',
	'<a href="javascript:alert(1)">x</a>',
	'<kbd onclick=alert(1)>x</kbd>',
	'<br onmouseover="alert(1)">',
	'<math><mtext><table><mglyph><style><!--</style><img title="--&gt;&lt;img src=1 onerror=alert(1)&gt;">',
	'<form action="https://evil.example"><input type=password name=p><button>ok</button></form>',
	'[x](javascript:alert(1))',
	'[x](JaVaScRiPt:alert(1))',
	'[x](java&#10;script:alert(1))',
	'[x](&#106;avascript:alert(1))',
	'[x](<java\tscript:alert(1)>)',
	'[x](%6aavascript:alert(1))',
	'[x](vbscript:msgbox(1))',
	'[x](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)',
	'![x](data:image/svg+xml;base64,PHN2ZyBvbmxvYWQ9YWxlcnQoMSk+)',
	'![x](data:image/png;base64,AAAA)',
	'![x](javascript:alert(1))',
	'<javascript:alert(1)>',
	'[x]: javascript:alert(1)\n\n[x]',
	'![" onerror="alert(1)](x.png)',
	'![x](x.png "\\" onerror=\\"alert(1)")',
	'[x](https://a.example "\\"><script>alert(1)</script>")',
	'```"><script>alert(1)</script>\ncode\n```',
	'```x" onclick="alert(1)\ncode\n```',
	'| a |\n|---|\n| <img src=x onerror=alert(1)> |',
	'- [ ] "><img src=x onerror=alert(1)>',
	'[^"><script>]: x\n\ny[^"><script>]',
	'[x](file:///etc/passwd)',
	'[x](blob:https://a.example/1)'
];

/** Syntax the WYSIWYG must either understand or leave alone. Name, then source. */
export const TRICKY: Record<string, string> = {
	empty: '',
	blank: '\n\n',
	'one line': 'Morgen kommt der Container.',
	'no final newline': '# Titel\n\nText',
	'crlf line ends': '# Titel\r\n\r\nErste Zeile\r\nzweite Zeile\r\n\r\n- a\r\n- b\r\n',
	'leading blank lines': '\n\n# Titel\n\nText\n\n\n',
	'setext headings': 'Titel\n=====\n\nUnterzeile\n-----\n\nText\n',
	'closed atx heading': '## Titel ##\n\n#   viel Platz\n',
	'emphasis styles': 'Das ist *kursiv*, _kursiv_, **fett**, __fett__, ***beides*** und ~~weg~~.\n',
	'emphasis in words': 'un*frag*würdig, snake_case_name, 2*3*4, a * b * c, __init__.py\n',
	'special characters':
		'Preis: 5 * 3 = 15 €, <nicht> & "so", C:\\Temp\\neu, 1. Platz, #1, [x], a_b, `, ~x~, |\n',
	escapes: '\\*kein Stern\\*, \\# keine Überschrift, 1\\. kein Punkt, \\[keine\\]\\(Klammer\\)\n',
	'line that looks like a list': 'Wir brauchen\n\\- nichts\n\\+ alles\n1986\\. Ein gutes Jahr.\n',
	entities: 'Copyright &copy; 2026 &amp; &lt;b&gt; &#8364; &nbsp;Ende\n',
	'hard breaks': 'Zeile eins  \nZeile zwei\\\nZeile drei\nZeile vier\n',
	'bullet markers': '* eins\n* zwei\n\n+ drei\n+ vier\n\n- fünf\n- sechs\n',
	'nested lists':
		'- a\n  - b\n    - c\n      1. d\n      2. e\n  - f\n- g\n\n1. eins\n   - zwei\n   - drei\n2. vier\n',
	'loose list': '- eins\n\n- zwei\n\n  Absatz im Punkt\n\n- drei\n',
	'list with blocks':
		'1. Schritt\n\n   ```sh\n   make build\n   ```\n\n2. Schritt\n\n   > Hinweis\n\n   | a | b |\n   |---|---|\n   | 1 | 2 |\n',
	'ordered start': '7. sieben\n8. acht\n\n3) drei\n4) vier\n',
	'task lists':
		'- [ ] offen\n- [x] fertig\n- [X] auch fertig\n  - [ ] innen\n- normaler Punkt\n\n1. [ ] nummeriert\n2. [x] und fertig\n',
	'empty list items': '- \n- a\n-\n\n- [ ] \n- [x]\n',
	quotes: '> Zitat\n> zweite Zeile\n>\n> > innen\n>\n> - Liste\n> - im Zitat\n\n> faul\nweiter\n',
	code: 'Inline `code`, ``mit ` drin``, `` ` `` und ` a `.\n\n```js\nconst a = `x`;\n```\n\n~~~\ntilde\n~~~\n\n````md\n```\ninnen\n```\n````\n\n    eingerückt\n    zwei\n',
	'empty code block': '```\n```\n\n```yaml\n\n```\n',
	table:
		'| Posten | Menge | Preis |\n|:--|:-:|--:|\n| Fliesen `60x60` | 6 m² | **239,40 €** |\n| a \\| b | | [Link](https://example.org) |\n',
	'table without edges': 'a | b\n--|--\n1 | 2\n3 | 4\n',
	'table after text': 'Text direkt davor\n| a | b |\n|---|---|\n| 1 | 2 |\nund danach\n',
	links:
		'[Text](https://example.org), [mit Titel](https://example.org "Ein Titel"), <https://example.org>, https://example.org/a_b_c?x=1&y=2, www.example.org, <mail@example.org>, [leer]() und [Klammern](https://example.org/a_(b)).\n',
	'reference links':
		'Siehe [die Anleitung][anl] und [Baumarkt] oder [so][].\n\n[anl]: https://example.org/anleitung "Titel"\n[baumarkt]: https://example.org/baumarkt\n[so]: <https://example.org/so>\n',
	images:
		'![Entwurf](/api/v1/attachments/12/raw)\n\n![a](/api/v1/attachments/1/raw)\n![b](/api/v1/attachments/2/raw)\n\nText ![inline](https://example.org/x.png "Titel") Text\n\n[![verlinkt](/og.png)](https://example.org)\n\n![Name mit \\[Klammern\\]](/api/v1/attachments/3/raw)\n',
	attachments:
		'[Angebot Fliesenleger.pdf](/api/v1/attachments/7/raw)\n![IMG_2041.jpeg](/api/v1/attachments/8/raw)\n',
	'upload placeholder': 'Text\n\n![IMG_1.jpeg wird hochgeladen …]()\n',
	footnotes:
		'Ohne Lieferung[^1] und ohne Montage[^montage].\n\n[^1]: Lieferung kostet 49 € extra.\n[^montage]: Montage macht der Nachbar.\n\n    Mit einem zweiten Absatz.\n\nUnd eine^[direkt im Text] auch.\n',
	html: '<details>\n<summary>Mehr</summary>\n\nVersteckter **Text**\n\n</details>\n\nText mit <kbd>Strg</kbd> + <kbd>R</kbd>, H<sub>2</sub>O, x<sup>2</sup>, <mark>wichtig</mark>, Zeile<br>Umbruch und <span style="color:red">rot</span>.\n\n<!-- ein Kommentar -->\n\n<p align="center"><img src="logo.png" width="100"></p>\n',
	'mentions and refs':
		'Fragen an @Maja Honig, Elektrik macht @Willi. Siehe BAD-12 und GAR-3, nicht RAL-9010. mail@example.org\n',
	rules: 'oben\n\n---\n\n***\n\n___\n\nunten\n',
	'front matter': '---\ntitle: Seite\ntags: [a, b]\n---\n\n# Seite\n',
	'heading levels': '# 1\n## 2\n### 3\n#### 4\n##### 5\n###### 6\n####### 7\n',
	'tight blocks': '# Titel\nText direkt\n- Liste direkt\n> Zitat direkt\n```\ncode\n```\nEnde\n',
	'trailing spaces': 'Text   \n\n- a  \n- b\t\n\n\t\n',
	tabs: '-\ta\n\t-\tb\n\n\tcode mit tab\n',
	unicode: 'Größe: 90 × 120 cm · „Zitat“ – 😀 👨‍👩‍👧 \u00a0geschützt\u200b\n',
	'long paragraph':
		'Ein langer Absatz, der im Quelltext\nvon Hand umbrochen ist, weil der\nEditor das so gemacht hat.\n',
	'star line': '*\n\n**\n\n* * *\n\n_ _\n',
	numbers: '2026\\. war gut. 1) nicht. 12:30 Uhr, 3 - 4, +49 170, -5 °C, = Summe\n',
	'link in emphasis':
		'**[fett verlinkt](https://example.org)** und [*kursiv*](https://example.org) und [`code`](/x)\n',
	'adjacent marks': '**fett***kursiv*~~weg~~`code`**fett** ** kein fett ** a**b**c\n',
	'marks around spaces': '**fett **normal, *kursiv*. Und **„Zitat“**danach und **fett**.\n',
	'code with pipes in table': '| a |\n|---|\n| `a \\| b` |\n| x<br>y |\n'
};
