import { quarterHour } from '#lib/utils/date.js';

const CACHE_TTL = 5 * 60 * 1000; // 5 minutes

/**
 * Whether data that was asked for at this time (in milliseconds) can still be shown without asking
 * again. A new quarter of an hour may be a new day on the server, which moves days from upcoming to
 * used, or starts a new vacation year.
 */
export function isFresh(requestedAt: number): boolean {
	const now = Date.now();
	return now - requestedAt < CACHE_TTL && quarterHour(now) === quarterHour(requestedAt);
}
