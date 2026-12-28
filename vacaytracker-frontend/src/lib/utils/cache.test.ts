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
		['at once', '12:00:00', '12:00:00', true],
		['after less than 5 minutes', '12:00:00', '12:04:59', true],
		['after 5 minutes', '12:00:00', '12:05:00', false],
		['before a day can begin', '18:28:00', '18:29:59', true],
		['when a day begins in India', '18:28:00', '18:30:00', false],
		['when a day begins in New Zealand', '11:14:59', '11:15:00', false]
	])('%s (%s -> %s UTC): %s', (_, requested, now, fresh) => {
		vi.setSystemTime(`2026-06-30T${now}Z`);

		expect(isFresh(Date.parse(`2026-06-30T${requested}Z`))).toBe(fresh);
	});
});
