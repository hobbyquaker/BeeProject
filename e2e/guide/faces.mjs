// The profile pictures of the guide's four friends: drawn here, so nobody's photo is needed.
const face = (ground, body) =>
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="384" height="384"><rect width="100" height="100" fill="${ground}"/>${body}</svg>`;
const eyes = (y = 52, dx = 14, r = 4.5) =>
	`<circle cx="${50 - dx}" cy="${y}" r="${r}" fill="#2b1b12"/><circle cx="${50 + dx}" cy="${y}" r="${r}" fill="#2b1b12"/>` +
	`<circle cx="${51.5 - dx}" cy="${y - 1.5}" r="${r / 3}" fill="#fff"/><circle cx="${51.5 + dx}" cy="${y - 1.5}" r="${r / 3}" fill="#fff"/>`;

export const faces = {
	// a cat
	mila: face(
		'#ff8fa3',
		'<path d="M20 50 L22 16 L44 32 Z M80 50 L78 16 L56 32 Z" fill="#5b4a6b"/><path d="M26 40 L27 25 L38 33 Z M74 40 L73 25 L62 33 Z" fill="#ffb3c1"/>' +
			'<ellipse cx="50" cy="58" rx="33" ry="29" fill="#5b4a6b"/><ellipse cx="50" cy="69" rx="15" ry="11" fill="#efe6f5"/>' +
			'<circle cx="36" cy="54" r="7.5" fill="#d8f36a"/><circle cx="64" cy="54" r="7.5" fill="#d8f36a"/><ellipse cx="36" cy="54" rx="2.6" ry="6" fill="#2b1b12"/><ellipse cx="64" cy="54" rx="2.6" ry="6" fill="#2b1b12"/>' +
			'<path d="M46 64 h8 l-4 5 z" fill="#ff8fa3"/><path d="M50 69 q-4 6 -8 2 M50 69 q4 6 8 2" stroke="#2b1b12" stroke-width="2" fill="none" stroke-linecap="round"/>'
	),
	// a fox
	emre: face(
		'#4cc9f0',
		'<path d="M16 46 L20 12 L46 32 Z M84 46 L80 12 L54 32 Z" fill="#f3722c"/><path d="M23 36 L25 22 L36 31 Z M77 36 L75 22 L64 31 Z" fill="#43261a"/>' +
			'<path d="M14 48 Q50 14 86 48 Q78 74 50 90 Q22 74 14 48 Z" fill="#f3722c"/><path d="M16 52 Q38 50 50 72 Q62 50 84 52 Q76 74 50 90 Q24 74 16 52 Z" fill="#fff4e6"/>' +
			eyes(52, 17) +
			'<ellipse cx="50" cy="76" rx="6" ry="4.5" fill="#2b1b12"/>'
	),
	// a panda
	zoe: face(
		'#80ed99',
		'<circle cx="24" cy="28" r="13" fill="#2b2b33"/><circle cx="76" cy="28" r="13" fill="#2b2b33"/><ellipse cx="50" cy="56" rx="36" ry="32" fill="#fff"/>' +
			'<ellipse cx="34" cy="54" rx="10" ry="12" fill="#2b2b33" transform="rotate(20 34 54)"/><ellipse cx="66" cy="54" rx="10" ry="12" fill="#2b2b33" transform="rotate(-20 66 54)"/>' +
			'<circle cx="36" cy="52" r="4" fill="#fff"/><circle cx="64" cy="52" r="4" fill="#fff"/><ellipse cx="50" cy="67" rx="5.5" ry="4" fill="#2b2b33"/><path d="M42 74 q8 7 16 0" stroke="#2b2b33" stroke-width="2.4" fill="none" stroke-linecap="round"/>'
	),
	// a frog
	finn: face(
		'#ffd166',
		'<circle cx="30" cy="32" r="16" fill="#52b788"/><circle cx="70" cy="32" r="16" fill="#52b788"/><ellipse cx="50" cy="60" rx="38" ry="29" fill="#52b788"/>' +
			'<circle cx="30" cy="31" r="10" fill="#fff"/><circle cx="70" cy="31" r="10" fill="#fff"/><circle cx="32" cy="32" r="5" fill="#2b1b12"/><circle cx="68" cy="32" r="5" fill="#2b1b12"/>' +
			'<path d="M24 62 Q50 84 76 62" stroke="#1b4332" stroke-width="3.6" fill="none" stroke-linecap="round"/><circle cx="20" cy="60" r="4" fill="#95d5b2"/><circle cx="80" cy="60" r="4" fill="#95d5b2"/>'
	)
};
