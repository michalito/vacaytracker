import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { isFresh } from './cache.js';

describe('isFresh', () => {
	beforeEach(() => {
		vi.useFakeTimers({ toFake: ['Date'] });
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it.each([
		['at once', [30, 12, 0, 0], true],
		['after 4:59 minutes', [30, 12, 4, 59], true],
		['after 5 minutes', [30, 12, 5, 0], false]
	] as const)('is %s: %j -> %s', (_, [day, hours, minutes, seconds], fresh) => {
		const requestedAt = new Date(2026, 5, 30, 12).getTime();
		vi.setSystemTime(new Date(2026, 5, day, hours, minutes, seconds));

		expect(isFresh(requestedAt)).toBe(fresh);
	});

	it('is over when a new day starts', () => {
		const requestedAt = new Date(2026, 5, 30, 23, 59).getTime();

		vi.setSystemTime(new Date(2026, 5, 30, 23, 59, 59));
		expect(isFresh(requestedAt)).toBe(true);
		vi.setSystemTime(new Date(2026, 6, 1));
		expect(isFresh(requestedAt)).toBe(false);
	});
});
