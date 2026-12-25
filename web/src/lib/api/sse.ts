/**
 * The live update client: one EventSource on `/api/v1/events` with typed events and
 * reconnect with backoff. The stores subscribe through `live` (lib/stores/live.svelte.ts);
 * views normally use that and not this class.
 */
import { API_BASE } from './http';
import { LIVE_EVENT_TYPES, type LiveEvents, type LiveEventType } from './types';

export type LiveStatus = 'idle' | 'connecting' | 'open' | 'reconnecting';

type Handler<K extends LiveEventType> = (data: LiveEvents[K]) => void;

export interface LiveClientOptions {
	url?: string;
	/** For tests and the dev mock. */
	eventSource?: (url: string) => EventSource;
	minDelay?: number;
	maxDelay?: number;
	onStatus?: (status: LiveStatus) => void;
	/** Called after a reconnect: events may have been missed, so views should refetch. */
	onReconnect?: () => void;
	/**
	 * Called when a connection could not be opened. An EventSource does not tell why: the server may
	 * be away, or the session is over (401) and somebody has to ask.
	 */
	onRefused?: () => void;
}

export class LiveClient {
	status: LiveStatus = 'idle';
	private es: EventSource | null = null;
	private timer: ReturnType<typeof setTimeout> | null = null;
	private attempt = 0;
	private wasOpen = false;
	/** The first tries failed: what is on the screen may be from before (the copies on the device). */
	private failed = false;
	private handlers = new Map<LiveEventType, Set<Handler<LiveEventType>>>();
	private opts: Required<Pick<LiveClientOptions, 'url' | 'minDelay' | 'maxDelay'>> &
		LiveClientOptions;

	constructor(opts: LiveClientOptions = {}) {
		this.opts = { url: API_BASE + '/events', minDelay: 1000, maxDelay: 30000, ...opts };
	}

	/** Subscribe to one event type; returns the unsubscribe function. */
	on<K extends LiveEventType>(type: K, handler: Handler<K>): () => void {
		let set = this.handlers.get(type);
		if (!set) this.handlers.set(type, (set = new Set()));
		const s = set;
		s.add(handler as Handler<LiveEventType>);
		return () => {
			s.delete(handler as Handler<LiveEventType>);
		};
	}

	start(): void {
		if (this.es || this.timer) return;
		this.connect();
	}

	stop(): void {
		if (this.timer) clearTimeout(this.timer);
		this.timer = null;
		this.es?.close();
		this.es = null;
		this.attempt = 0;
		this.wasOpen = false;
		this.failed = false;
		this.setStatus('idle');
	}

	/**
	 * Reconnect right now: the device was asleep or offline, and a connection that looks open may
	 * be dead. Counts as a reconnect, so views fetch what they have missed.
	 */
	wake(): void {
		if (this.status === 'idle') return;
		if (this.timer) clearTimeout(this.timer);
		const es = this.es;
		this.es = null;
		es?.close();
		this.attempt = 0;
		this.connect();
	}

	private setStatus(s: LiveStatus) {
		if (this.status === s) return;
		this.status = s;
		this.opts.onStatus?.(s);
	}

	private connect() {
		this.timer = null;
		this.setStatus(this.wasOpen ? 'reconnecting' : 'connecting');
		const make = this.opts.eventSource ?? ((url: string) => new EventSource(url));
		const es = (this.es = make(this.opts.url));

		let opened = false;
		es.onopen = () => {
			opened = true;
			this.attempt = 0;
			const again = this.wasOpen || this.failed;
			this.wasOpen = true;
			this.setStatus('open');
			if (again) this.opts.onReconnect?.();
		};
		// We do the reconnect ourselves: the browser's own retry gives up on HTTP errors
		// (for example a 502 while the server restarts).
		es.onerror = () => {
			es.close();
			if (this.es !== es) return;
			this.es = null;
			this.failed = true;
			this.setStatus('reconnecting');
			const delay = Math.min(this.opts.maxDelay, this.opts.minDelay * 2 ** this.attempt++);
			this.timer = setTimeout(() => this.connect(), delay);
			if (!opened) this.opts.onRefused?.();
		};
		for (const type of LIVE_EVENT_TYPES) {
			es.addEventListener(type, (ev) => this.dispatch(type, (ev as MessageEvent).data));
		}
	}

	private dispatch(type: LiveEventType, raw: string) {
		let data: LiveEvents[LiveEventType];
		try {
			data = JSON.parse(raw);
		} catch {
			return;
		}
		for (const h of this.handlers.get(type) ?? []) {
			try {
				h(data);
			} catch (e) {
				console.error('live handler failed', type, e);
			}
		}
	}
}
