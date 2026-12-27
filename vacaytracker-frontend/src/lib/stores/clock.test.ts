import { render } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clock } from './clock.svelte.js';
import EffectHarness from './__tests__/EffectHarness.svelte';

describe('clock', () => {
	beforeEach(() => {
		vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
		vi.setSystemTime(new Date(2026, 5, 30, 23, 58, 30));
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it('tells the current local day to code that is not reactive', () => {
		expect(clock.today).toBe('2026-06-30');

		vi.setSystemTime(new Date(2026, 6, 1));

		expect(clock.today).toBe('2026-07-01');
	});

	it('moves whatever renders it on to the next day', async () => {
		const seen: string[] = [];
		render(EffectHarness, { props: { run: () => void seen.push(clock.today) } });
		expect(seen).toEqual(['2026-06-30']);

		vi.advanceTimersByTime(2 * 60 * 1000);
		await tick();

		expect(seen.at(-1)).toBe('2026-07-01');
	});

	it('stops checking when nothing renders it any more', async () => {
		const { unmount } = render(EffectHarness, { props: { run: () => void clock.today } });
		expect(vi.getTimerCount()).toBe(1);

		unmount();
		await tick();

		expect(vi.getTimerCount()).toBe(0);
	});
});
