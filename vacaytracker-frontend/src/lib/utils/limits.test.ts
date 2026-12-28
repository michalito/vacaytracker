import { describe, it, expect } from 'vitest';
import { getPasswordError } from './limits';

describe('getPasswordError', () => {
	it.each([
		['1234567', 'Password must be at least 8 characters'],
		['12345678', undefined],
		['🏝️'.repeat(3), 'Password must be at least 8 characters'],
		['é'.repeat(8), undefined],
		['a'.repeat(72), undefined],
		['a'.repeat(73), 'Password is too long'],
		['é'.repeat(37), 'Password is too long']
	])('checks %s like the API', (password, error) => {
		expect(getPasswordError(password)).toBe(error);
	});
});
