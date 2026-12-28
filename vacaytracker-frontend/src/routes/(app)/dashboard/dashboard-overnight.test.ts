import { render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Balance, TeamVacation, User, VacationRequest } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real stores and the real page run. The stores live as long
// as the test file, so this scenario has a file of its own.
vi.mock('#lib/api/admin.js', () => ({
	adminApi: { listUsers: vi.fn(), pendingRequests: vi.fn() }
}));
vi.mock('#lib/api/auth.js', () => ({ authApi: { login: vi.fn() } }));
vi.mock('#lib/api/calendar.js', () => ({ calendarApi: { getMonth: vi.fn() } }));
vi.mock('#lib/api/settings.js', () => ({ settingsApi: { getPublic: vi.fn() } }));
vi.mock('#lib/api/vacation.js', () => ({ vacationApi: { list: vi.fn() } }));

import { mockBalance, mockYear } from '#lib/__mocks__/balance.js';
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
const alices: TeamVacation = { ...dates, id: 'v2', userId: 'u2', userName: 'Alice Smith' };

function figure(label: string) {
	return screen.getByText(label).parentElement;
}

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
		let july = [bobs];
		vi.mocked(calendarApi.getMonth).mockImplementation(async (month, year) => ({
			month,
			year,
			vacations: month === 7 ? july : []
		}));
		vi.mocked(settingsApi.getPublic).mockRejectedValue(new Error('not needed'));
		let balances: Balance[] = [mockBalance({ upcoming: 3 })];
		vi.mocked(vacationApi.list).mockImplementation(async () => ({
			requests: [own],
			total: 1,
			balances
		}));
		vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [], total: 0 });
		vi.mocked(adminApi.listUsers).mockResolvedValue({
			users: [{ ...captain, yearlyDays: null, balance: mockBalance() }],
			pagination: { page: 1, limit: 1, total: 2, totalPages: 2 },
			vacationYear: mockYear,
			totalBalance: 0
		});
		await auth.login(captain.email, 'password');

		render(TooltipHarness, { props: { component: DashboardPage } });
		expect(await screen.findByText('days upcoming')).toBeInTheDocument();
		expect(screen.getByText('Next escape: Jul 1-3')).toBeInTheDocument();
		expect(await screen.findByText('No one is currently on vacation')).toBeInTheDocument();
		expect(figure('On Leave Today')).toHaveTextContent('0');
		expect(figure('Upcoming This Week')).toHaveTextContent('1'); // it starts next month

		july = [bobs, alices]; // approved while nobody looks at the page
		balances = [mockBalance({ used: 3 })];
		vi.advanceTimersByTime(8 * 60 * 60 * 1000);

		expect(await screen.findByText('days used')).toBeInTheDocument();
		expect(screen.queryByText('days upcoming')).not.toBeInTheDocument();
		expect(screen.getByText('Current escape: Jul 1-3')).toBeInTheDocument();
		expect(
			await screen.findByRole('button', { name: "Bob Jones's vacation details" })
		).toBeInTheDocument();
		expect(
			await screen.findByRole('button', { name: "Alice Smith's vacation details" })
		).toBeInTheDocument();
		expect(figure('On Leave Today')).toHaveTextContent('2');
		expect(figure('Upcoming This Week')).toHaveTextContent('0');
		expect(screen.queryByText('No one is currently on vacation')).not.toBeInTheDocument();
	});
});
