import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { User, VacationRequest } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real stores and the real page run
vi.mock('#lib/api/admin.js', () => ({
	adminApi: { listUsers: vi.fn(), pendingRequests: vi.fn() }
}));
vi.mock('#lib/api/auth.js', () => ({ authApi: { login: vi.fn(), me: vi.fn() } }));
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
import { toast } from '#lib/stores/toast.svelte.js';
import DashboardPage from './+page.svelte';

const captain: User = {
	id: 'u1',
	email: 'captain@example.com',
	name: 'Captain Hook',
	role: 'admin',
	vacationBalance: 20,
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

describe('dashboard page', () => {
	beforeEach(async () => {
		toast.dismissAll();
		vi.spyOn(console, 'error').mockImplementation(() => {});
		vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user: captain });
		await auth.login(captain.email, 'password');
	});

	// Each section loads on its own: one failure used to leave the rest loading forever
	it('shows what it can when the other requests fail, and recovers', async () => {
		vi.mocked(calendarApi.getMonth).mockRejectedValue(new Error('Calendar is down'));
		vi.mocked(settingsApi.getPublic).mockRejectedValue(new Error('Settings are down'));
		vi.mocked(vacationApi.list).mockRejectedValue(new Error('Requests are down'));
		vi.mocked(authApi.me).mockResolvedValue({ ...captain, vacationBalance: 12 });
		vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [pending], total: 1 });
		vi.mocked(adminApi.listUsers).mockResolvedValue({
			users: [captain],
			pagination: { page: 1, limit: 1, total: 2, totalPages: 2 }
		});

		render(TooltipHarness, { props: { component: DashboardPage } });

		expect(await screen.findByText('Alice Smith')).toBeInTheDocument();
		expect(await screen.findByText('Your requests could not be loaded')).toBeInTheDocument();
		expect(toast.toasts).toMatchObject([
			{ title: 'Failed to load team vacations', description: 'Calendar is down' }
		]);

		vi.mocked(vacationApi.list).mockResolvedValue({ requests: [], total: 0 });
		await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }));

		expect(await screen.findByRole('tab', { name: 'Pending' })).toBeInTheDocument();
		expect(screen.getByText('days left').parentElement).toHaveTextContent('12');
	});
});
