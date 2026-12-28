import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ManagedUser } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real admin store and the real page run
vi.mock('#lib/api/admin.js', () => ({ adminApi: { listUsers: vi.fn(), setDaysLeft: vi.fn() } }));

import { mockBalance } from '#lib/__mocks__/balance.js';
import { adminApi } from '#lib/api/admin.js';
import { ApiException } from '#lib/api/client.js';
import BalancesPage from './+page.svelte';

const alice: ManagedUser = {
	id: 'u1',
	email: 'alice@example.com',
	name: 'Alice Smith',
	role: 'employee',
	yearlyDays: null,
	balance: mockBalance({ used: 5 }),
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
};

/** Alice on the first page of a team that has more pages */
function serve(user: ManagedUser, totalBalance: number) {
	vi.mocked(adminApi.listUsers).mockResolvedValue({
		users: [user],
		pagination: { page: 1, limit: 20, total: 41, totalPages: 3 },
		vacationYear: { from: user.balance.from, to: user.balance.to },
		totalBalance
	});
}

function figure(label: string) {
	return screen.getByText(label).parentElement;
}

describe('admin balances page', () => {
	beforeEach(() => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it('shows the figures of the whole team, also after an edit, and recovers from failures', async () => {
		vi.mocked(adminApi.listUsers).mockRejectedValue(new Error('offline'));
		const user = userEvent.setup();
		render(BalancesPage);
		expect(await screen.findByRole('alert')).toHaveTextContent('The balances could not be loaded');
		expect(screen.queryByText('No users found')).not.toBeInTheDocument();
		expect(figure('Total Users')).toHaveTextContent('–');
		expect(figure('Total Days Left')).toHaveTextContent('–');
		expect(figure('Average Days Left')).toHaveTextContent('–');

		serve(alice, 820);
		await user.click(screen.getByRole('button', { name: 'Try again' }));
		expect(await screen.findByText('Alice Smith')).toBeInTheDocument();
		expect(screen.queryByRole('alert')).not.toBeInTheDocument();
		expect(screen.getByText('Vacation year 1 Jan 2026 – 31 Dec 2026')).toBeInTheDocument();
		expect(figure('Total Users')).toHaveTextContent('41');
		expect(figure('Total Days Left')).toHaveTextContent('820');
		expect(figure('Average Days Left')).toHaveTextContent('20');

		const corrected = { ...alice, balance: mockBalance({ total: 35, used: 5 }) };
		vi.mocked(adminApi.setDaysLeft).mockResolvedValue(corrected);
		serve(corrected, 830);
		await user.click(screen.getByRole('button', { name: 'Edit balance for Alice Smith' }));
		const input = screen.getByRole('spinbutton');
		await user.clear(input);
		await user.type(input, '30{Enter}');

		expect(await screen.findByText('830')).toBeInTheDocument();
		expect(adminApi.setDaysLeft).toHaveBeenCalledExactlyOnceWith('u1', 30, alice.balance);
	});

	it('moves on to the new vacation year, but not an edit that has begun before', async () => {
		vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
		vi.setSystemTime(new Date(2026, 11, 31, 23, 58));
		serve(alice, 820);
		const user = userEvent.setup();
		render(BalancesPage);
		await user.click(await screen.findByRole('button', { name: 'Edit balance for Alice Smith' }));

		const balance = mockBalance({ from: '2027-01-01', to: '2027-12-31' });
		serve({ ...alice, balance }, 1025);
		vi.advanceTimersByTime(5 * 60 * 1000);

		expect(await screen.findByText('Vacation year 1 Jan 2027 – 31 Dec 2027')).toBeInTheDocument();
		expect(figure('Total Days Left')).toHaveTextContent('1025');
		vi.mocked(adminApi.setDaysLeft).mockRejectedValue(
			new ApiException('BALANCE_CHANGED', 'It is another year', 409, { ...balance })
		);
		await user.keyboard('12{Enter}');
		expect(adminApi.setDaysLeft).toHaveBeenLastCalledWith('u1', 12, alice.balance);
		await waitFor(() => expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument());
	});
});
