/** What this browser is and whether it can show notifications. Pure, so the rules can be tested. */

export interface Surroundings {
	userAgent: string;
	touchPoints: number;
	/** Opened from the home screen, without browser bars. */
	standalone: boolean;
	/** https, or this machine itself. */
	secure: boolean;
	/** The browser has what it takes: service worker, PushManager, Notification. */
	capable: boolean;
}

/** Why there can be no notifications here: `null` when there can. */
export type Obstacle = 'home-screen' | 'insecure' | 'unsupported' | null;

/** iPhone and iPad, whatever browser: Apple gives them all the same rules. An iPad says it is a Mac. */
export function isAppleTouch(on: Pick<Surroundings, 'userAgent' | 'touchPoints'>): boolean {
	return (
		/iPhone|iPad|iPod/.test(on.userAgent) || (/Macintosh/.test(on.userAgent) && on.touchPoints > 1)
	);
}

export function obstacle(on: Surroundings): Obstacle {
	if (!on.secure) return 'insecure';
	// In a tab, iOS hides PushManager and Notification; only the app on the home screen has them.
	if (isAppleTouch(on) && !on.standalone) return 'home-screen';
	return on.capable ? null : 'unsupported';
}

/** What the list of devices calls this one: "iPhone", "Firefox, Windows". */
export function deviceName(on: Pick<Surroundings, 'userAgent' | 'touchPoints'>): string {
	const ua = on.userAgent;
	if (/iPhone|iPod/.test(ua)) return 'iPhone';
	if (isAppleTouch(on)) return 'iPad';
	// The first that fits: most of them also claim to be Chrome, and all to be Safari.
	const browser =
		[
			[/Edg(A|iOS)?\//, 'Edge'],
			[/OPR\//, 'Opera'],
			[/SamsungBrowser\//, 'Samsung Internet'],
			[/Firefox\//, 'Firefox'],
			[/Chrom(e|ium)\//, 'Chrome'],
			[/Safari\//, 'Safari']
		].find(([re]) => (re as RegExp).test(ua))?.[1] ?? 'Browser';
	const system =
		[
			[/Android/, 'Android'],
			[/Windows/, 'Windows'],
			[/Macintosh/, 'Mac'],
			[/CrOS/, 'ChromeOS'],
			[/Linux/, 'Linux']
		].find(([re]) => (re as RegExp).test(ua))?.[1] ?? '';
	return system ? `${browser}, ${system}` : (browser as string);
}
