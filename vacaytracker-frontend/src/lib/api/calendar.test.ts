import { describe, it, expect, vi, beforeEach } from 'vitest';

vi.mock('./vacation', () => ({
	vacationApi: {
		team: vi.fn()
	}
}));

import { vacationApi } from './vacation';
import { calendarApi } from './calendar';

const mockTeam = vi.mocked(vacationApi.team);

describe('calendarApi', () => {
	beforeEach(() => {
		mockTeam.mockReset();
	});

	describe('getMonth', () => {
		it('delegates to vacationApi.team with month and year', async () => {
			const mockResponse = { vacations: [], month: 6, year: 2025 };
			mockTeam.mockResolvedValueOnce(mockResponse);

			const result = await calendarApi.getMonth(6, 2025);

			expect(mockTeam).toHaveBeenCalledWith(6, 2025);
			expect(result).toEqual(mockResponse);
		});
	});
});
