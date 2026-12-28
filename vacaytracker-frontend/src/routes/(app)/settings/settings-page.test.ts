import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { User } from '#lib/types/index.js';

vi.mock('#lib/api/auth.js', () => ({ authApi: { login: vi.fn() } }));
vi.mock('#lib/api/vacation.js', () => ({ vacationApi: { list: vi.fn() } }));

import { mockBalance } from '#lib/__mocks__/balance.js';
import { authApi } from '#lib/api/auth.js';
import { vacationApi } from '#lib/api/vacation.js';
import { auth } from '#lib/stores/auth.svelte.js';
import SettingsPage from './+page.svelte';

const alice: User = {
	id: 'u1',
	email: 'alice@example.com',
	name: 'Alice Smith',
	role: 'employee',
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
};

describe('settings page', () => {
	beforeEach(async () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user: alice });
		await auth.login(alice.email, 'password');
	});

	it('shows no balance until it could be loaded', async () => {
		vi.mocked(vacationApi.list).mockRejectedValue(new Error('offline'));
		render(SettingsPage);

		expect(await screen.findByRole('alert')).toHaveTextContent('could not be loaded');
		expect(screen.getByText('days available').parentElement).toHaveTextContent('–');

		const balances = [mockBalance({ used: 10, pending: 3 })];
		vi.mocked(vacationApi.list).mockResolvedValue({ requests: [], total: 0, balances });
		await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }));

		const text = await screen.findByText(/of 25 days available until/);
		expect(text.parentElement).toHaveTextContent('12');
		expect(screen.queryByRole('alert')).not.toBeInTheDocument();
	});
});
