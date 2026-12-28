import type { Balance } from '#lib/types/index.js';

/** A balance as the API would compute it */
export function mockBalance(days: Partial<Omit<Balance, 'left' | 'available'>> = {}): Balance {
	const balance = {
		from: '2026-01-01',
		to: '2026-12-31',
		total: 25,
		used: 0,
		upcoming: 0,
		pending: 0,
		...days
	};
	const left = balance.total - balance.used - balance.upcoming;
	return { ...balance, left, available: left - balance.pending };
}
