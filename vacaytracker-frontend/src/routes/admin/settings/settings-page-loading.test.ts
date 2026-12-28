import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';

vi.mock('#lib/api/admin.js', () => ({
	adminApi: { getSettings: vi.fn() }
}));

import { adminApi } from '#lib/api/admin.js';
import SettingsPage from './+page.svelte';

// In a file of its own, because the store keeps the settings once they are loaded
it('has nothing to edit until the settings are loaded', async () => {
	const user = userEvent.setup();
	vi.spyOn(console, 'error').mockImplementation(() => {});
	const saveButton = () => screen.getByRole('button', { name: 'Save Changes' });
	vi.mocked(adminApi.getSettings).mockRejectedValue(new Error('offline'));
	render(SettingsPage);

	expect(await screen.findByRole('alert')).toHaveTextContent('The settings could not be loaded');
	expect(screen.queryByLabelText('Default Vacation Days')).not.toBeInTheDocument();
	expect(document.querySelector('.skeleton-shimmer')).not.toBeInTheDocument();
	expect(saveButton()).toBeDisabled();

	// Different from every default, so that a made-up value cannot pass for a loaded one
	vi.mocked(adminApi.getSettings).mockResolvedValue({
		id: 'settings',
		weekendPolicy: { excludeWeekends: true, excludedDays: [5, 6] },
		newsletter: { enabled: true, frequency: 'monthly', dayOfMonth: 9, lastSentAt: null },
		defaultVacationDays: 22,
		vacationResetMonth: 4,
		updatedAt: '2026-12-01T00:00:00Z'
	});
	await user.click(screen.getByRole('button', { name: 'Try again' }));

	expect(await screen.findByLabelText('Default Vacation Days')).toHaveValue(22);
	expect(screen.queryByRole('alert')).not.toBeInTheDocument();
	expect(screen.getByLabelText('Vacation Year Starts In')).toHaveTextContent('April');
	expect(screen.getByRole('checkbox', { name: 'Friday' })).toBeChecked();
	expect(screen.getByRole('checkbox', { name: 'Sunday' })).not.toBeChecked();
	expect(screen.getByLabelText('Day of Month')).toHaveTextContent('9');
	expect(saveButton()).toBeDisabled();
});
