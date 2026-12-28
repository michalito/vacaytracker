import { formatDateISO } from '#lib/utils/date.js';

const CACHE_TTL = 5 * 60 * 1000; // 5 minutes

/**
 * Whether data that was asked for at this time (in milliseconds) can still be shown without asking
 * again. Data of yesterday cannot: a new day moves days from upcoming to used, or starts a new
 * vacation year.
 */
export function isFresh(requestedAt: number): boolean {
	return (
		Date.now() - requestedAt < CACHE_TTL &&
		formatDateISO(new Date(requestedAt)) === formatDateISO(new Date())
	);
}
