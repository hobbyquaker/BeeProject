/**
 * Who is on a task, from `TaskSummary.commissioned`: for the todo view and the cards, so that
 * work somebody else does reads like that.
 */
import type { Commission, CommissionAction, CommissionedSummary } from '$lib/api';
import { daysFromToday, formatClock, formatDate, formatDay } from '$lib/i18n/index.svelte';
import { clockOf, formatAppointment, nameOf } from './format';
import { partlyPaid, quietDays, stepOf } from './logic';
import { t } from './messages';

export type ProviderMoment = 'undated' | 'ahead' | 'now' | 'over';

/** Where today is, seen from the appointment. */
export function providerMoment(
	c: Pick<CommissionedSummary, 'appointment_start' | 'appointment_end'>
): ProviderMoment {
	if (!c.appointment_start) return 'undated';
	if (daysFromToday(c.appointment_start) > 0) return 'ahead';
	return daysFromToday(c.appointment_end ?? c.appointment_start) >= 0 ? 'now' : 'over';
}

/** A sentence without its full stop: "waiting for Miller, appointment 12 Jan". */
export function providerText(c: CommissionedSummary): string {
	const { contractor, appointment_start: start, appointment_end: end } = c;
	const moment = providerMoment(c);
	const until = moment === 'now' && end !== null && end !== start;
	const values = {
		who: contractor ?? '',
		date: until ? endText(c) : formatAppointment(c)
	};
	const key = until ? 'nowUntil' : moment;
	const text = contractor === null ? t(`booked.${key}`, values) : t(`provider.${key}`, values);
	return key === 'now' ? withClock(text, c) : text;
}

/** "… today, 14:00" */
const withClock = (text: string, c: CommissionedSummary) =>
	[text, clockOf(c)].filter(Boolean).join(', ');

/** The last day, with the time it ends: "13 Jan, 16:00". */
function endText(c: CommissionedSummary): string {
	const day = formatDate(c.appointment_end ?? c.appointment_start!);
	return c.appointment_end_time ? `${day}, ${formatClock(c.appointment_end_time)}` : day;
}

/** For a chip or a card: "Miller, 12 Jan", "Miller, Today, 14:00". */
export function providerShort(c: CommissionedSummary): string {
	const moment = providerMoment(c);
	const day = moment === 'undated' ? '' : formatDay(c.appointment_start!);
	const at = c.appointment_start_time && formatClock(c.appointment_start_time);
	const when =
		moment === 'now' && !clockOf(c)
			? t('provider.now1')
			: at && moment !== 'over'
				? `${day}, ${at}`
				: day;
	return [c.contractor, when].filter(Boolean).join(', ') || t('stage.commissioned');
}

/** A booking as `TaskSummary.commissioned` tells it. */
export function commissionedOf(c: Commission): CommissionedSummary {
	return {
		title: c.title,
		contractor: c.contractor?.name ?? null,
		appointment_start: c.appointment_start,
		appointment_end: c.appointment_end,
		appointment_start_time: c.appointment_start_time,
		appointment_end_time: c.appointment_end_time
	};
}

/** What the user has to do about a booking, in the words of the bookings overview. */
export function ownStepText(action: CommissionAction, c: Commission): string {
	const kind = stepOf(c, action);
	if (kind === null || kind === 'confirm_done') return providerText(commissionedOf(c));
	if (kind === 'compare') return t('step.decide', { who: nameOf(c) });
	return t(kind === 'pay' && partlyPaid(c) ? 'step.payRest' : `step.${kind}`, { who: nameOf(c) });
}

/**
 * What a task of the todo view's group "waiting for service providers" waits for: somebody who is
 * booked, or, with nobody booked, `requested` quotes, of which `c` is the oldest.
 */
export function waitingText(c: Commission, requested: number): string {
	if (c.state !== 'requested') return comingText(commissionedOf(c));
	const who = c.contractor?.name;
	const what =
		requested > 1
			? t(who ? 'asked.several' : 'asked.severalPlain', { count: requested, who: who ?? '' })
			: t(who ? 'asked.one' : 'asked.plain', { who: who ?? '' });
	const days = quietDays(c);
	const when =
		days < 2 ? t(days ? 'asked.yesterday' : 'asked.today') : t('asked.ago', { count: days });
	return `${what} ${when}`;
}

/** Good to know that it is going on: "Miller is coming in 5 days". A sentence without its full stop. */
export function comingText(c: CommissionedSummary): string {
	const { appointment_start: start, appointment_end: end } = c;
	const moment = providerMoment(c);
	const who = c.contractor ?? t('coming.somebody');
	if (moment === 'undated' || moment === 'over') return t(`coming.${moment}`, { who });
	const days = daysFromToday(start!);
	if (moment === 'ahead')
		return days === 1 ? t('coming.tomorrow', { who }) : t('coming.ahead', { who, count: days });
	const left = daysFromToday(end ?? start!);
	if (left > 0) return t('coming.nowUntil', { who, date: endText(c) });
	return days === 0 ? withClock(t('coming.today', { who }), c) : t('coming.lastDay', { who });
}
