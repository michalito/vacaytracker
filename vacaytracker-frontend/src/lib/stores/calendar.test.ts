import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

// Mock the calendar API -- hoisted above resetModules
vi.mock('#lib/api/calendar.js', () => ({
	calendarApi: {
		getMonth: vi.fn()
	}
}));

const mockVacation = (overrides = {}) => ({
	id: 'v1',
	userId: 'u1',
	userName: 'Alice',
	startDate: '2025-06-01',
	endDate: '2025-06-05',
	totalDays: 5,
	...overrides
});

describe('calendar store', () => {
	let calendar: (typeof import('#lib/stores/calendar.svelte.js'))['calendar'];
	let calendarApi: (typeof import('#lib/api/calendar.js'))['calendarApi'];

	beforeEach(async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date(2025, 5, 15)); // June 15, 2025
		vi.clearAllMocks();
		vi.resetModules();

		const storeModule = await import('#lib/stores/calendar.svelte.js');
		const apiModule = await import('#lib/api/calendar.js');
		calendar = storeModule.calendar;
		calendarApi = apiModule.calendarApi;
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	describe('navigation', () => {
		it('has correct initial state', () => {
			expect(calendar.viewType).toBe('month');
			expect(calendar.currentMonth).toBe(6); // June
			expect(calendar.currentYear).toBe(2025);
			expect(calendar.isLoading).toBe(false);
			expect(calendar.error).toBeNull();
			expect(calendar.showAll).toBe(true);
		});

		it('goToNext in month view advances by 1 month', () => {
			expect(calendar.currentMonth).toBe(6);
			expect(calendar.currentYear).toBe(2025);

			calendar.goToNext();

			expect(calendar.currentMonth).toBe(7);
			expect(calendar.currentYear).toBe(2025);
		});

		it('goToPrevious in month view goes back by 1 month', () => {
			expect(calendar.currentMonth).toBe(6);

			calendar.goToPrevious();

			expect(calendar.currentMonth).toBe(5);
			expect(calendar.currentYear).toBe(2025);
		});

		it('goToNext in week view advances by 7 days', () => {
			calendar.setViewType('week');
			const dateBefore = new Date(calendar.currentDate);

			calendar.goToNext();

			const dateAfter = new Date(calendar.currentDate);
			const diffMs = dateAfter.getTime() - dateBefore.getTime();
			const diffDays = diffMs / (1000 * 60 * 60 * 24);
			expect(diffDays).toBe(7);
		});

		it('goToPrevious in week view goes back by 7 days', () => {
			calendar.setViewType('week');
			const dateBefore = new Date(calendar.currentDate);

			calendar.goToPrevious();

			const dateAfter = new Date(calendar.currentDate);
			const diffMs = dateBefore.getTime() - dateAfter.getTime();
			const diffDays = diffMs / (1000 * 60 * 60 * 24);
			expect(diffDays).toBe(7);
		});

		it('goToToday resets to current date', () => {
			// Navigate away first
			calendar.goToNext();
			calendar.goToNext();
			expect(calendar.currentMonth).toBe(8); // August

			calendar.goToToday();

			// Should be back to June 2025 (the faked system time)
			expect(calendar.currentMonth).toBe(6);
			expect(calendar.currentYear).toBe(2025);
		});
	});

	describe('view switching', () => {
		it('setViewType changes the viewType', () => {
			expect(calendar.viewType).toBe('month');

			calendar.setViewType('week');

			expect(calendar.viewType).toBe('week');

			calendar.setViewType('month');

			expect(calendar.viewType).toBe('month');
		});
	});

	describe('filtering', () => {
		it('showAll defaults to true and filteredVacations returns all vacations', async () => {
			const vacations = [
				mockVacation({ id: 'v1', userId: 'u1', userName: 'Alice' }),
				mockVacation({ id: 'v2', userId: 'u2', userName: 'Bob' })
			];

			vi.mocked(calendarApi.getMonth).mockResolvedValue({
				vacations,
				month: 6,
				year: 2025
			});

			await calendar.ensureDataForCurrentView();

			expect(calendar.showAll).toBe(true);
			expect(calendar.filteredVacations).toHaveLength(2);
		});

		it('toggleUserFilter sets showAll false and adds userId to selectedUserIds', async () => {
			const vacations = [
				mockVacation({ id: 'v1', userId: 'u1', userName: 'Alice' }),
				mockVacation({ id: 'v2', userId: 'u2', userName: 'Bob' })
			];

			vi.mocked(calendarApi.getMonth).mockResolvedValue({
				vacations,
				month: 6,
				year: 2025
			});

			await calendar.ensureDataForCurrentView();

			calendar.toggleUserFilter('u1');

			expect(calendar.showAll).toBe(false);
			expect(calendar.selectedUserIds.has('u1')).toBe(true);
			expect(calendar.filteredVacations).toHaveLength(1);
			expect(calendar.filteredVacations[0].userId).toBe('u1');
		});

		it('toggleUserFilter twice removes the userId', () => {
			calendar.toggleUserFilter('u1');
			expect(calendar.selectedUserIds.has('u1')).toBe(true);

			calendar.toggleUserFilter('u1');
			expect(calendar.selectedUserIds.has('u1')).toBe(false);
		});

		it('clearFilters sets showAll true and clears selectedUserIds', () => {
			calendar.toggleUserFilter('u1');
			calendar.toggleUserFilter('u2');
			expect(calendar.showAll).toBe(false);
			expect(calendar.selectedUserIds.size).toBe(2);

			calendar.clearFilters();

			expect(calendar.showAll).toBe(true);
			expect(calendar.selectedUserIds.size).toBe(0);
		});

		it('selectNone sets showAll false with empty selectedUserIds resulting in empty filteredVacations', async () => {
			const vacations = [mockVacation({ id: 'v1', userId: 'u1' })];

			vi.mocked(calendarApi.getMonth).mockResolvedValue({
				vacations,
				month: 6,
				year: 2025
			});

			await calendar.ensureDataForCurrentView();

			calendar.selectNone();

			expect(calendar.showAll).toBe(false);
			expect(calendar.selectedUserIds.size).toBe(0);
			expect(calendar.filteredVacations).toHaveLength(0);
		});
	});

	describe('data fetching', () => {
		it('ensureDataForCurrentView in month view calls calendarApi.getMonth with current month/year', async () => {
			vi.mocked(calendarApi.getMonth).mockResolvedValue({
				vacations: [mockVacation()],
				month: 6,
				year: 2025
			});

			await calendar.ensureDataForCurrentView();

			expect(calendarApi.getMonth).toHaveBeenCalledWith(6, 2025);
			expect(calendar.filteredVacations).toHaveLength(1);
			expect(calendar.isLoading).toBe(false);
			expect(calendar.error).toBeNull();
		});

		it('ensureDataForCurrentView uses cache on second call', async () => {
			vi.mocked(calendarApi.getMonth).mockResolvedValue({
				vacations: [mockVacation()],
				month: 6,
				year: 2025
			});

			await calendar.ensureDataForCurrentView();
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(1);

			// Second call within cache TTL should not hit API
			await calendar.ensureDataForCurrentView();
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(1);
		});

		it('loads one month for the dashboard while the next seven days are in it', async () => {
			vi.setSystemTime(new Date(2025, 5, 23));
			const june = { vacations: [mockVacation()], month: 6, year: 2025 };
			vi.mocked(calendarApi.getMonth).mockResolvedValue(june);

			await calendar.fetchOverview();

			expect(vi.mocked(calendarApi.getMonth).mock.calls).toEqual([[6, 2025]]);
			expect(calendar.nextSevenDaysVacations).toEqual(june.vacations);
		});

		it('loads the next month as well once the next seven days reach it', async () => {
			vi.setSystemTime(new Date(2025, 5, 24));
			const acrossMonths = mockVacation({ startDate: '2025-06-28', endDate: '2025-07-02' });
			const inJuly = mockVacation({ id: 'v2', startDate: '2025-07-01', endDate: '2025-07-01' });
			vi.mocked(calendarApi.getMonth).mockImplementation(async (month, year) => ({
				vacations: month === 7 ? [acrossMonths, inJuly] : [acrossMonths],
				month,
				year
			}));

			await calendar.ensureDataForCurrentView(); // June
			expect(calendar.nextSevenDaysVacations).toBeNull(); // July is not known yet
			await calendar.fetchOverview();

			expect(calendar.nextSevenDaysVacations).toEqual([acrossMonths, inJuly]);
			expect(calendar.currentMonthVacations).toEqual([acrossMonths]);
		});

		it('shows a week that spans two months', async () => {
			vi.mocked(calendarApi.getMonth).mockImplementation(async (month, year) => ({
				vacations: [mockVacation(), mockVacation({ id: `v${month}` })],
				month,
				year
			}));
			calendar.goToNext();
			calendar.goToNext(); // August 15
			calendar.setViewType('week');
			calendar.goToNext();
			calendar.goToNext(); // Monday August 25 to Sunday August 31
			await calendar.ensureDataForCurrentView();
			expect(vi.mocked(calendarApi.getMonth).mock.calls).toEqual([[8, 2025]]);
			expect(calendar.filteredVacations.map((v) => v.id)).toEqual(['v1', 'v8']);

			for (let week = 0; week < 4; week++) calendar.goToPrevious(); // July 28 to August 3
			await calendar.ensureDataForCurrentView();
			expect(calendar.filteredVacations.map((v) => v.id)).toEqual(['v1', 'v7', 'v8']);
		});

		it('refresh reloads the current month and other months when they are viewed again', async () => {
			const july = { vacations: [mockVacation({ id: 'july' })], month: 7, year: 2025 };
			vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [], month: 6, year: 2025 });
			await calendar.ensureDataForCurrentView();
			calendar.goToNext();
			vi.mocked(calendarApi.getMonth).mockResolvedValue(july);
			await calendar.ensureDataForCurrentView();
			vi.mocked(calendarApi.getMonth).mockClear();

			vi.mocked(calendarApi.getMonth).mockResolvedValue({
				vacations: [mockVacation()],
				month: 6,
				year: 2025
			});
			await calendar.refresh();

			expect(vi.mocked(calendarApi.getMonth).mock.calls).toEqual([[6, 2025]]);
			expect(calendar.currentMonthVacations).toHaveLength(1);
			expect(calendar.filteredVacations).toEqual(july.vacations); // still visible while stale

			await calendar.ensureDataForCurrentView();
			expect(calendarApi.getMonth).toHaveBeenLastCalledWith(7, 2025);
		});

		it('forgets a deleted user in every month and in the filter', async () => {
			vi.spyOn(console, 'error').mockImplementation(() => {});
			const bobs = mockVacation({ id: 'v2', userId: 'u2', userName: 'Bob' });
			vi.mocked(calendarApi.getMonth).mockImplementation(async (month, year) => ({
				vacations: [mockVacation(), bobs],
				month,
				year
			}));
			calendar.goToNext();
			await calendar.ensureDataForCurrentView(); // July
			await calendar.fetchOverview(); // June
			calendar.toggleUserFilter('u1');
			calendar.toggleUserFilter('u2');
			vi.mocked(calendarApi.getMonth).mockRejectedValue(new Error('offline'));

			await calendar.removeUser('u1');

			expect(calendar.availableUsers).toEqual([{ id: 'u2', name: 'Bob' }]);
			expect([...calendar.selectedUserIds]).toEqual(['u2']);
			expect(calendar.filteredVacations).toEqual([bobs]); // July
			expect(calendar.currentMonthVacations).toEqual([bobs]); // June
			expect(calendar.overviewError).toBe('offline'); // it was refreshed as well
		});

		it('refresh keeps the current data when the server cannot be reached', async () => {
			vi.spyOn(console, 'error').mockImplementation(() => {});
			vi.mocked(calendarApi.getMonth).mockResolvedValue({
				vacations: [mockVacation()],
				month: 6,
				year: 2025
			});
			await calendar.fetchOverview();
			vi.mocked(calendarApi.getMonth).mockRejectedValue(new Error('offline'));

			await expect(calendar.refresh()).resolves.toBeUndefined();

			expect(calendar.currentMonthVacations).toHaveLength(1);
			expect(calendar.overviewError).toBe('offline');

			vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [], month: 6, year: 2025 });
			await calendar.fetchOverview();
			expect(calendar.currentMonthVacations).toEqual([]);
			expect(calendar.overviewError).toBeNull();
		});

		it('does not report the failure of a fetch that a later one made up for', async () => {
			const june = { month: 6, year: 2025 };
			const old = Promise.withResolvers<Awaited<ReturnType<typeof calendarApi.getMonth>>>();
			vi.mocked(calendarApi.getMonth).mockReturnValueOnce(old.promise);
			const loading = calendar.fetchOverview();
			vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [mockVacation()], ...june });

			await calendar.refresh();
			old.reject(new Error('timeout'));
			await loading;

			expect(calendar.overviewError).toBeNull();
		});

		it('refresh is not undone by an older answer that arrives late', async () => {
			const june = { month: 6, year: 2025 };
			const old = Promise.withResolvers<Awaited<ReturnType<typeof calendarApi.getMonth>>>();
			vi.mocked(calendarApi.getMonth).mockReturnValueOnce(old.promise);
			const loading = calendar.fetchOverview();
			vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [mockVacation()], ...june });

			await calendar.refresh();
			old.resolve({ vacations: [], ...june });
			await loading;

			expect(calendar.currentMonthVacations).toHaveLength(1);
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(2);
		});

		it('keeps the answer to the later of two overlapping fetches', async () => {
			const june = { month: 6, year: 2025 };
			const old = Promise.withResolvers<Awaited<ReturnType<typeof calendarApi.getMonth>>>();
			vi.mocked(calendarApi.getMonth).mockReturnValueOnce(old.promise);
			const dashboard = calendar.fetchOverview();
			vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [mockVacation()], ...june });

			await calendar.ensureDataForCurrentView();
			old.resolve({ vacations: [], ...june });
			await dashboard;

			expect(calendar.currentMonthVacations).toHaveLength(1);
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(2);
		});

		it('asks again for a month that was read before a refresh', async () => {
			const july = { month: 7, year: 2025 };
			const old = Promise.withResolvers<Awaited<ReturnType<typeof calendarApi.getMonth>>>();
			calendar.goToNext();
			vi.mocked(calendarApi.getMonth).mockReturnValueOnce(old.promise);
			const loading = calendar.ensureDataForCurrentView();
			vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [mockVacation()], ...july });

			await calendar.refresh(); // loads June only
			old.resolve({ vacations: [], ...july });
			await loading;

			expect(calendarApi.getMonth).toHaveBeenLastCalledWith(7, 2025);
			expect(calendar.filteredVacations).toHaveLength(1);
		});

		it('does not blame the month being viewed for the failure of an earlier one', async () => {
			const june = Promise.withResolvers<Awaited<ReturnType<typeof calendarApi.getMonth>>>();
			vi.mocked(calendarApi.getMonth).mockReturnValueOnce(june.promise);
			const loadingJune = calendar.ensureDataForCurrentView();
			calendar.goToNext();
			vi.mocked(calendarApi.getMonth).mockReturnValueOnce(new Promise(() => {}));
			calendar.ensureDataForCurrentView();

			june.reject(new Error('timeout'));
			await loadingJune;

			expect(calendar.error).toBeNull();
			expect(calendar.isLoading).toBe(true);
		});

		it('ensureDataForCurrentView sets error on failure', async () => {
			vi.mocked(calendarApi.getMonth).mockRejectedValue(new Error('Network error'));

			await calendar.ensureDataForCurrentView();

			expect(calendar.error).toBe('Network error');
			expect(calendar.isLoading).toBe(false);
		});
	});
});
