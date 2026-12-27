import { render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { TeamVacation, User, VacationRequest } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real stores and the real page run. The stores live as long
// as the test file, so this scenario has a file of its own.
vi.mock('#lib/api/admin.js', () => ({
	adminApi: { listUsers: vi.fn(), pendingRequests: vi.fn() }
}));
vi.mock('#lib/api/auth.js', () => ({ authApi: { login: vi.fn() } }));
vi.mock('#lib/api/calendar.js', () => ({ calendarApi: { getMonth: vi.fn() } }));
vi.mock('#lib/api/settings.js', () => ({ settingsApi: { getPublic: vi.fn() } }));
vi.mock('#lib/api/vacation.js', () => ({ vacationApi: { list: vi.fn() } }));

import { adminApi } from '#lib/api/admin.js';
import { authApi } from '#lib/api/auth.js';
import { calendarApi } from '#lib/api/calendar.js';
import { settingsApi } from '#lib/api/settings.js';
import { vacationApi } from '#lib/api/vacation.js';
import TooltipHarness from '#lib/components/ui/__tests__/TooltipHarness.svelte';
import { auth } from '#lib/stores/auth.svelte.js';
import DashboardPage from './+page.svelte';

const captain: User = {
	id: 'u1',
	email: 'captain@example.com',
	name: 'Captain Hook',
	role: 'admin',
	vacationBalance: 20,
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
};

const dates = { startDate: '2030-07-01', endDate: '2030-07-03', totalDays: 3 };

const own: VacationRequest = {
	...dates,
	id: 'r1',
	userId: 'u1',
	userName: 'Captain Hook',
	status: 'approved',
	createdAt: '2030-01-01T00:00:00Z',
	updatedAt: '2030-01-01T00:00:00Z'
};

const bobs: TeamVacation = { ...dates, id: 'v1', userId: 'u3', userName: 'Bob Jones' };

describe('dashboard page left open overnight', () => {
	beforeEach(() => {
		vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
		vi.setSystemTime(new Date(2030, 5, 30, 23, 58)); // June 30, 2030
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it('moves on to the new day and month without being touched', async () => {
		vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user: captain });
		vi.mocked(calendarApi.getMonth).mockImplementation(async (month, year) => ({
			month,
			year,
			vacations: month === 7 ? [bobs] : []
		}));
		vi.mocked(settingsApi.getPublic).mockRejectedValue(new Error('not needed'));
		vi.mocked(vacationApi.list).mockResolvedValue({
			requests: [own],
			total: 1,
			vacationBalance: 20
		});
		vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [], total: 0 });
		vi.mocked(adminApi.listUsers).mockResolvedValue({
			users: [captain],
			pagination: { page: 1, limit: 1, total: 2, totalPages: 2 },
			totalBalance: 0
		});
		await auth.login(captain.email, 'password');

		render(TooltipHarness, { props: { component: DashboardPage } });
		expect(await screen.findByText('days upcoming')).toBeInTheDocument();
		expect(screen.getByText('Next escape: Jul 1-3')).toBeInTheDocument();
		expect(await screen.findByText('No one is currently on vacation')).toBeInTheDocument();

		vi.advanceTimersByTime(3 * 60 * 1000);

		expect(await screen.findByText('days used this year')).toBeInTheDocument();
		expect(screen.queryByText('days upcoming')).not.toBeInTheDocument();
		expect(screen.getByText('Current escape: Jul 1-3')).toBeInTheDocument();
		expect(
			await screen.findByRole('button', { name: "Bob Jones's vacation details" })
		).toBeInTheDocument();
		expect(screen.queryByText('No one is currently on vacation')).not.toBeInTheDocument();
	});
});
