import { render, screen, waitFor, within } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { User, VacationRequest } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real stores and the real page run
vi.mock('#lib/api/admin.js', () => ({
	adminApi: { listUsers: vi.fn(), pendingRequests: vi.fn(), reviewRequest: vi.fn() }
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
import { admin } from '#lib/stores/admin.svelte.js';
import DashboardPage from './+page.svelte';

const captain: User = {
	id: 'u1',
	email: 'captain@example.com',
	name: 'Captain Hook',
	role: 'admin',
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
};

const pending: VacationRequest = {
	id: 'r1',
	userId: 'u2',
	userName: 'Alice Smith',
	startDate: '2030-06-10',
	endDate: '2030-06-12',
	totalDays: 3,
	status: 'pending',
	createdAt: '2030-01-01T00:00:00Z',
	updatedAt: '2030-01-01T00:00:00Z'
};

async function retry(message: string) {
	const alert = screen.getByText(message).closest<HTMLElement>('[role="alert"]')!;
	await userEvent.setup().click(within(alert).getByRole('button', { name: 'Try again' }));
}

function figure(label: string) {
	return screen.getByText(label).parentElement;
}

describe('dashboard page', () => {
	beforeEach(async () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user: captain });
		await auth.login(captain.email, 'password');
	});

	// Each section loads on its own: one failure used to leave the rest loading forever
	it('shows what it can when the other requests fail, and recovers', async () => {
		vi.mocked(calendarApi.getMonth).mockRejectedValue(new Error('Calendar is down'));
		vi.mocked(settingsApi.getPublic).mockRejectedValue(new Error('Settings are down'));
		vi.mocked(vacationApi.list).mockRejectedValue(new Error('Requests are down'));
		vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [pending], total: 1 });
		vi.mocked(adminApi.listUsers).mockResolvedValue({
			users: [{ ...captain, yearlyDays: null, balance: mockBalance() }],
			pagination: { page: 1, limit: 1, total: 2, totalPages: 2 },
			vacationYear: mockYear,
			totalBalance: 0
		});

		render(TooltipHarness, { props: { component: DashboardPage } });

		expect(await screen.findByText('Alice Smith')).toBeInTheDocument();
		await waitFor(() => expect(screen.getAllByRole('alert')).toHaveLength(2));
		// Nothing about the balance and the requests is known, which the first alert says
		expect(screen.queryByText('Your Vacation Balance')).not.toBeInTheDocument();
		expect(screen.queryByRole('tab', { name: 'Pending' })).not.toBeInTheDocument();
		// The size of the crew did load, the vacations did not: that is not the same as nobody
		expect(figure('Total Crew')).toHaveTextContent('2');
		expect(figure('On Leave Today')).toHaveTextContent('–');
		expect(figure('Upcoming This Week')).toHaveTextContent('–');
		expect(screen.queryByText('No one is currently on vacation')).not.toBeInTheDocument();

		const balances = [mockBalance({ used: 13 })];
		vi.mocked(vacationApi.list).mockResolvedValue({ requests: [], total: 0, balances });
		await retry('Your balance and requests could not be loaded');
		expect(await screen.findByRole('tab', { name: 'Pending' })).toBeInTheDocument();
		expect(figure('days available')).toHaveTextContent('12');

		vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [], month: 1, year: 2030 });
		await retry('The team overview could not be loaded');
		expect(await screen.findByText('No one is currently on vacation')).toBeInTheDocument();
		expect(figure('On Leave Today')).toHaveTextContent('0');
		expect(screen.queryByRole('alert')).not.toBeInTheDocument();
		expect(adminApi.listUsers).toHaveBeenCalledTimes(1); // it had not failed

		// The page is still open when an approval cannot be followed by the new calendar
		vi.mocked(calendarApi.getMonth).mockRejectedValue(new Error('Calendar is down'));
		vi.mocked(adminApi.reviewRequest).mockResolvedValue({ ...pending, status: 'approved' });
		await admin.reviewRequest('r1', 'approved');
		expect(await screen.findByText('The team overview could not be loaded')).toBeInTheDocument();
	});
});
