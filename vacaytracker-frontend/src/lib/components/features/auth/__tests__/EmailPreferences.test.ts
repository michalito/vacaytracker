import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { tick } from 'svelte';
import { describe, expect, it, vi } from 'vitest';
import type { Role } from '#lib/types/index.js';

vi.mock('#lib/api/auth.js', () => ({
	authApi: { login: vi.fn(), updateEmailPreferences: vi.fn() }
}));

import { authApi } from '#lib/api/auth.js';
import { auth } from '#lib/stores/auth.svelte.js';
import EmailPreferences from '../EmailPreferences.svelte';

const emailPreferences = { vacationUpdates: true, weeklyDigest: false, teamNotifications: true };

async function signIn(role: Role) {
	vi.mocked(authApi.login).mockResolvedValue({
		token: 'token',
		user: {
			id: 'u1',
			email: 'alice@example.com',
			name: 'Alice Smith',
			role,
			vacationBalance: 20,
			emailPreferences
		}
	});
	vi.mocked(authApi.updateEmailPreferences).mockResolvedValue({ emailPreferences });
	await auth.login('alice@example.com', 'password');
}

describe('EmailPreferences', () => {
	it('keeps an unsaved choice when the balance is refreshed', async () => {
		await signIn('employee');
		const user = userEvent.setup();
		render(EmailPreferences);

		await user.click(screen.getByRole('checkbox', { name: /newsletter/i }));
		auth.updateUser({ vacationBalance: 15 });
		await tick();
		await user.click(screen.getByRole('button', { name: /save/i }));

		// Only admins get emails about new requests, so an employee has no choice to save
		expect(screen.queryByRole('checkbox', { name: /review/i })).not.toBeInTheDocument();
		expect(authApi.updateEmailPreferences).toHaveBeenLastCalledWith({
			vacationUpdates: true,
			weeklyDigest: true
		});
	});

	it('lets admins choose whether they are told about new requests', async () => {
		await signIn('admin');
		const user = userEvent.setup();
		render(EmailPreferences);
		expect(screen.getByRole('checkbox', { name: /review/i })).toBeChecked();

		await user.click(screen.getByRole('checkbox', { name: /review/i }));
		await user.click(screen.getByRole('button', { name: /save/i }));

		expect(authApi.updateEmailPreferences).toHaveBeenLastCalledWith({
			...emailPreferences,
			teamNotifications: false
		});
	});
});
