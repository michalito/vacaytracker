import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { User } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real admin store and the real page run
vi.mock('#lib/api/admin.js', () => ({ adminApi: { listUsers: vi.fn(), updateBalance: vi.fn() } }));

import { adminApi } from '#lib/api/admin.js';
import BalancesPage from './+page.svelte';

const alice: User = {
	id: 'u1',
	email: 'alice@example.com',
	name: 'Alice Smith',
	role: 'employee',
	vacationBalance: 20,
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
};

/** Alice on the first page of a team that has more pages */
function serve(vacationBalance: number, totalBalance: number) {
	vi.mocked(adminApi.listUsers).mockResolvedValue({
		users: [{ ...alice, vacationBalance }],
		pagination: { page: 1, limit: 20, total: 41, totalPages: 3 },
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

	it('shows the figures of the whole team, also after an edit, and recovers from failures', async () => {
		vi.mocked(adminApi.listUsers).mockRejectedValue(new Error('offline'));
		const user = userEvent.setup();
		render(BalancesPage);
		expect(await screen.findByRole('alert')).toHaveTextContent('The balances could not be loaded');
		expect(screen.queryByText('No users found')).not.toBeInTheDocument();
		expect(figure('Total Users')).toHaveTextContent('–');
		expect(figure('Total Days Available')).toHaveTextContent('–');
		expect(figure('Average Balance')).toHaveTextContent('–');

		serve(20, 820);
		await user.click(screen.getByRole('button', { name: 'Try again' }));
		expect(await screen.findByText('Alice Smith')).toBeInTheDocument();
		expect(screen.queryByRole('alert')).not.toBeInTheDocument();
		expect(figure('Total Users')).toHaveTextContent('41');
		expect(figure('Total Days Available')).toHaveTextContent('820');
		expect(figure('Average Balance')).toHaveTextContent('20');

		vi.mocked(adminApi.updateBalance).mockResolvedValue({ ...alice, vacationBalance: 30 });
		serve(30, 830);
		await user.click(screen.getByRole('button', { name: 'Edit balance for Alice Smith' }));
		const input = screen.getByRole('spinbutton');
		await user.clear(input);
		await user.type(input, '30{Enter}');

		expect(await screen.findByText('830')).toBeInTheDocument();
	});
});
