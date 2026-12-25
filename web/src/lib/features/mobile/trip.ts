/** The shopping list as one needs it in the shop: what is left, by shop or by task. Pure. */
import type { ShoppingGroup, ShoppingItem, TaskSummary } from '$lib/api';
import { fullTitle } from '$lib/features/task/title';
import {
	filterGroups,
	groupByVendor,
	sum,
	wanted,
	type Sum,
	type VendorEntry
} from '$lib/features/shopping/logic';

export interface TripGroup {
	key: string;
	/** `null`: no shop is given. */
	title: string | null;
	/** Grouped by task: the task. */
	task: TaskSummary | null;
	entries: VendorEntry[];
	left: Sum;
}

export interface Trip {
	groups: TripGroup[];
	/** What is still to buy in the groups shown. */
	left: Sum;
	ordered: VendorEntry[];
	bought: VendorEntry[];
}

export interface TripOptions {
	by: 'shop' | 'task';
	/** Only this shop (`NO_VENDOR` for things without one), or `null` for all. */
	vendor: string | null;
	/** Ticked off on this trip: they stay in their place, so a wrong tick can be taken back. */
	keep: ReadonlySet<number>;
}

const flat = (groups: readonly ShoppingGroup[]): VendorEntry[] =>
	groups.flatMap((g) => g.items.map((item) => ({ item, task: g.task, next: g.next })));

const itemsOf = (entries: readonly VendorEntry[]): ShoppingItem[] => entries.map((e) => e.item);

export function plan(all: readonly ShoppingGroup[], { by, vendor, keep }: TripOptions): Trip {
	const list = filterGroups(wanted(all), { state: 'open', vendor, keep });
	const groups: TripGroup[] =
		by === 'shop'
			? groupByVendor(list).map((g) => ({
					key: `v${g.vendor ?? ''}`,
					title: g.vendor,
					task: null,
					entries: g.entries,
					left: g.open
				}))
			: list.map((g) => ({
					key: `t${g.task.id}`,
					title: fullTitle(g.task, g.parent),
					task: g.task,
					entries: flat([g]),
					left: sum(g.items, 'open')
				}));
	const rest = (state: 'ordered' | 'bought') =>
		flat(filterGroups(all, { state, vendor })).filter((e) => !keep.has(e.item.id));
	return {
		groups,
		left: sum(itemsOf(flat(list)), 'open'),
		ordered: rest('ordered'),
		// The last thing bought first: that is the one to take back.
		bought: rest('bought').sort((a, b) =>
			(b.item.bought_at ?? '').localeCompare(a.item.bought_at ?? '')
		)
	};
}
