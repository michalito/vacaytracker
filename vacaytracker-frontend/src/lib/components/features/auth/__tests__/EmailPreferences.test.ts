import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { tick } from 'svelte';
import { describe, expect, it, vi } from 'vitest';

vi.mock('#lib/api/auth.js', () => ({
	authApi: { login: vi.fn(), updateEmailPreferences: vi.fn() }
}));

import { authApi } from '#lib/api/auth.js';
import { auth } from '#lib/stores/auth.svelte.js';
import EmailPreferences from '../EmailPreferences.svelte';

describe('EmailPreferences', () => {
	it('keeps an unsaved choice when the balance is refreshed', async () => {
		const emailPreferences = {
			vacationUpdates: true,
			weeklyDigest: false,
			teamNotifications: true
		};
		vi.mocked(authApi.login).mockResolvedValue({
			token: 'token',
			user: {
				id: 'u1',
				email: 'alice@example.com',
				name: 'Alice Smith',
				role: 'employee',
				vacationBalance: 20,
				emailPreferences
			}
		});
		vi.mocked(authApi.updateEmailPreferences).mockResolvedValue({ emailPreferences });
		await auth.login('alice@example.com', 'password');
		const user = userEvent.setup();
		render(EmailPreferences);

		await user.click(screen.getByRole('checkbox', { name: /newsletter/i }));
		auth.updateUser({ vacationBalance: 15 });
		await tick();
		// Only admins get emails about new requests
		expect(screen.queryByRole('checkbox', { name: /review/i })).not.toBeInTheDocument();
		await user.click(screen.getByRole('button', { name: /save/i }));

		expect(authApi.updateEmailPreferences).toHaveBeenCalledWith({
			...emailPreferences,
			weeklyDigest: true
		});
	});
});
