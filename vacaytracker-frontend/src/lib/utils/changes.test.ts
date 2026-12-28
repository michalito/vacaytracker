import { describe, expect, it } from 'vitest';
import { changesBetween, withChanges } from './changes.js';

const saved = {
	days: 22 as number | null | undefined,
	policy: { active: true, days: [5, 6] },
	newsletter: { enabled: false, day: 1 }
};

describe('changes', () => {
	it('are empty without a difference', () => {
		expect(changesBetween(saved, structuredClone(saved))).toEqual({});
	});

	it('only contain what is different, also in nested objects', () => {
		const form = {
			days: 22,
			policy: { active: true, days: [6] },
			newsletter: { enabled: false, day: 28 }
		};
		expect(changesBetween(saved, form)).toEqual({ policy: { days: [6] }, newsletter: { day: 28 } });
	});

	it('include a field that was emptied', () => {
		for (const days of [null, undefined]) {
			const changes = changesBetween(saved, { ...saved, days });
			expect(Object.keys(changes)).toEqual(['days']);
			expect(withChanges(saved, changes).days).toBe(days);
		}
	});

	it('are applied to newer values without touching the others', () => {
		const changes = changesBetween(saved, { ...saved, newsletter: { enabled: false, day: 28 } });
		const newer = {
			days: 30,
			policy: { active: false, days: [0] },
			newsletter: { enabled: true, day: 2 }
		};

		expect(withChanges(newer, changes)).toEqual({
			...newer,
			newsletter: { enabled: true, day: 28 }
		});
		expect(newer.newsletter.day).toBe(2);
	});
});
