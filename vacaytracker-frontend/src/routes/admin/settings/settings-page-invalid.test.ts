import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

// Only the HTTP layer is mocked: the real admin store and the real page run. The store lives as
// long as the test file, so this scenario has a file of its own.
vi.mock('#lib/api/admin.js', () => ({
	adminApi: { getSettings: vi.fn(), updateSettings: vi.fn() }
}));

import { adminApi } from '#lib/api/admin.js';
import SettingsPage from './+page.svelte';

describe('admin settings page', () => {
	it('does not save an empty or impossible value', async () => {
		vi.mocked(adminApi.getSettings).mockResolvedValue({
			id: 'settings',
			weekendPolicy: { excludeWeekends: true, excludedDays: [5, 6] },
			newsletter: { enabled: false, frequency: 'monthly', dayOfMonth: 1, lastSentAt: null },
			defaultVacationDays: 22,
			vacationResetMonth: 1,
			updatedAt: '2026-12-01T00:00:00Z'
		});
		const user = userEvent.setup();
		render(SettingsPage);
		const days = await screen.findByLabelText('Default Vacation Days');
		const saveButton = screen.getByRole('button', { name: 'Save Changes' });

		await user.clear(days);
		await user.click(saveButton);
		await user.type(days, '400');
		await user.click(saveButton);

		expect(adminApi.updateSettings).not.toHaveBeenCalled();

		// Nobody could take a vacation if no weekday counted
		for (const day of ['Sunday', 'Monday', 'Tuesday', 'Wednesday']) {
			await user.click(screen.getByRole('checkbox', { name: day }));
		}
		expect(screen.getByRole('checkbox', { name: 'Thursday' })).toBeDisabled();
		expect(screen.getByRole('checkbox', { name: 'Wednesday' })).toBeEnabled();
	});
});
