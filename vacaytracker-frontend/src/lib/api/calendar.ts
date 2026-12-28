import { vacationApi } from './vacation';
import type { TeamVacationResponse } from '#lib/types/index.js';

export const calendarApi = {
	// Fetch team vacations for a single month
	getMonth: (month: number, year: number): Promise<TeamVacationResponse> => {
		return vacationApi.team(month, year);
	}
};
