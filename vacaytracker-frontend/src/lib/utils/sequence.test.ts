import { describe, expect, it } from 'vitest';
import { createSequence } from './sequence.js';

describe('createSequence', () => {
	it('knows only the most recent fetch as the latest', () => {
		const sequence = createSequence();

		const isFirstLatest = sequence.next();
		expect(isFirstLatest()).toBe(true);

		const isSecondLatest = sequence.next();
		expect(isFirstLatest()).toBe(false);
		expect(isSecondLatest()).toBe(true);
	});
});
