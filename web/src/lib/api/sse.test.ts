import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { LiveClient } from './sse';

class FakeEventSource extends EventTarget {
	static instances: FakeEventSource[] = [];
	onopen: (() => void) | null = null;
	onerror: (() => void) | null = null;
	closed = false;
	constructor(readonly url: string) {
		super();
		FakeEventSource.instances.push(this);
	}
	close() {
		this.closed = true;
	}
	send(type: string, data: unknown) {
		this.dispatchEvent(new MessageEvent(type, { data: JSON.stringify(data) }));
	}
}

const make = (url: string) => new FakeEventSource(url) as unknown as EventSource;
const last = () => FakeEventSource.instances[FakeEventSource.instances.length - 1];

beforeEach(() => {
	FakeEventSource.instances = [];
	vi.useFakeTimers();
});
afterEach(() => vi.useRealTimers());

describe('LiveClient', () => {
	it('connects to the events endpoint and delivers typed events', () => {
		const client = new LiveClient({ eventSource: make });
		const seen: number[] = [];
		const off = client.on('task.updated', (e) => seen.push(e.task.id));
		client.start();
		expect(last().url).toBe('/api/v1/events');
		last().onopen?.();
		expect(client.status).toBe('open');

		last().send('task.updated', { project_id: 1, actor_id: 2, task: { id: 7 } });
		last().send('task.deleted', { project_id: 1, actor_id: 2, task_id: 7, parent_id: null });
		expect(seen).toEqual([7]);

		off();
		last().send('task.updated', { project_id: 1, actor_id: 2, task: { id: 8 } });
		expect(seen).toEqual([7]);
	});

	it('survives a broken payload and a throwing handler', () => {
		const client = new LiveClient({ eventSource: make });
		const good = vi.fn();
		vi.spyOn(console, 'error').mockImplementation(() => {});
		client.on('project.updated', () => {
			throw new Error('boom');
		});
		client.on('project.updated', good);
		client.start();
		last().dispatchEvent(new MessageEvent('project.updated', { data: 'not json' }));
		last().send('project.updated', { project_id: 1, actor_id: null });
		expect(good).toHaveBeenCalledTimes(1);
	});

	it('reconnects with a growing delay and reports the reconnect', () => {
		const onReconnect = vi.fn();
		const statuses: string[] = [];
		const client = new LiveClient({
			eventSource: make,
			minDelay: 1000,
			maxDelay: 4000,
			onReconnect,
			onStatus: (s) => statuses.push(s)
		});
		client.start();
		last().onopen?.();
		expect(onReconnect).not.toHaveBeenCalled();

		last().onerror?.();
		expect(client.status).toBe('reconnecting');
		expect(FakeEventSource.instances).toHaveLength(1);
		vi.advanceTimersByTime(1000);
		expect(FakeEventSource.instances).toHaveLength(2);

		// fails again: the delay doubles
		last().onerror?.();
		vi.advanceTimersByTime(1999);
		expect(FakeEventSource.instances).toHaveLength(2);
		vi.advanceTimersByTime(1);
		expect(FakeEventSource.instances).toHaveLength(3);

		last().onopen?.();
		expect(onReconnect).toHaveBeenCalledTimes(1);
		expect(statuses).toEqual(['connecting', 'open', 'reconnecting', 'open']);
	});

	it('wakes up: a connection that looks open is replaced at once, and that is a reconnect', () => {
		const onReconnect = vi.fn();
		const client = new LiveClient({ eventSource: make, onReconnect });
		client.wake();
		expect(FakeEventSource.instances).toHaveLength(0); // never started
		client.start();
		const first = last();
		first.onopen?.();
		client.wake();
		expect(first.closed).toBe(true);
		expect(FakeEventSource.instances).toHaveLength(2);
		last().onopen?.();
		expect(onReconnect).toHaveBeenCalledTimes(1);
		// Waiting for the next try: not a second connection beside it.
		last().onerror?.();
		client.wake();
		vi.advanceTimersByTime(60_000);
		expect(FakeEventSource.instances).toHaveLength(3);
	});

	it('tells when a connection was refused, not when an open one broke', () => {
		const onRefused = vi.fn();
		const client = new LiveClient({ eventSource: make, onRefused });
		client.start();
		last().onopen?.();
		last().onerror?.(); // the server ended the stream
		expect(onRefused).not.toHaveBeenCalled();
		vi.advanceTimersByTime(1000);
		last().onerror?.(); // and does not take us back
		expect(onRefused).toHaveBeenCalledTimes(1);
		client.stop();
	});

	it('stops cleanly', () => {
		const client = new LiveClient({ eventSource: make });
		client.start();
		const es = last();
		es.onerror?.();
		client.stop();
		vi.advanceTimersByTime(60_000);
		expect(FakeEventSource.instances).toHaveLength(1);
		expect(es.closed).toBe(true);
		expect(client.status).toBe('idle');
	});
});
