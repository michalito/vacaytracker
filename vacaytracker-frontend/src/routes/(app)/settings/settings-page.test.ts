import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { User } from '#lib/types/index.js';

vi.mock('#lib/api/auth.js', () => ({ authApi: { login: vi.fn(), me: vi.fn() } }));
vi.mock('#lib/api/vacation.js', () => ({ vacationApi: { list: vi.fn() } }));

import { authApi } from '#lib/api/auth.js';
import { vacationApi } from '#lib/api/vacation.js';
import { auth } from '#lib/stores/auth.svelte.js';
import SettingsPage from './+page.svelte';

const alice: User = {
	id: 'u1',
	email: 'alice@example.com',
	name: 'Alice Smith',
	role: 'employee',
	vacationBalance: 20,
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
};

describe('settings page', () => {
	beforeEach(async () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user: alice });
		await auth.login(alice.email, 'password');
	});

	it('says that the balance may be out of date until it could be refreshed', async () => {
		vi.mocked(vacationApi.list).mockResolvedValue({ requests: [], total: 0 });
		vi.mocked(authApi.me).mockRejectedValue(new Error('offline'));
		render(SettingsPage);

		expect(await screen.findByRole('alert')).toHaveTextContent('may be out of date');
		expect(screen.getByText('days left').parentElement).toHaveTextContent('20');

		vi.mocked(authApi.me).mockResolvedValue({ ...alice, vacationBalance: 12 });
		await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }));

		expect(await screen.findByText('12')).toBeInTheDocument();
		expect(screen.queryByRole('alert')).not.toBeInTheDocument();
	});
});
