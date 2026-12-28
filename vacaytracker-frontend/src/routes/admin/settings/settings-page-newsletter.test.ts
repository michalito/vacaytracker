import { render, screen } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

vi.mock('#lib/api/admin.js', () => ({
	adminApi: { getSettings: vi.fn() }
}));

import { adminApi } from '#lib/api/admin.js';
import SettingsPage from './+page.svelte';

// The server makes the newsletter with the saved frequency, not with the one that is being chosen
describe('newsletter on the admin settings page', () => {
	it('can only be sent and previewed with the saved frequency', async () => {
		vi.mocked(adminApi.getSettings).mockResolvedValue({
			id: 'settings',
			weekendPolicy: { excludeWeekends: true, excludedDays: [0, 6] },
			newsletter: { enabled: true, frequency: 'monthly', dayOfMonth: 9, lastSentAt: null },
			defaultVacationDays: 25,
			vacationResetMonth: 1,
			updatedAt: '2026-12-01T00:00:00Z'
		});
		const user = userEvent.setup();
		render(SettingsPage);
		const choose = async (frequency: string) => {
			await user.click(await screen.findByLabelText('Frequency'));
			// Without a layout, Bits does not show the options, so they have no accessible name
			const options = await screen.findAllByRole('option', { hidden: true });
			await user.click(options.find((option) => option.textContent.trim() === frequency)!);
		};
		const newsletter = () => screen.getByRole('heading', { name: 'Newsletter Settings' });
		const buttons = () =>
			['Preview', 'Send Now'].map((name) =>
				[...newsletter().closest('div')!.parentElement!.querySelectorAll('button')].find(
					(button) => button.textContent.trim() === name
				)
			);
		await screen.findByLabelText('Frequency');
		for (const button of buttons()) expect(button).toBeEnabled();

		await choose('Weekly');
		for (const button of buttons()) expect(button).toBeDisabled();
		expect(screen.getByText(/Save the new frequency/)).toBeInTheDocument();

		await choose('Monthly');
		for (const button of buttons()) expect(button).toBeEnabled();
		expect(screen.queryByText(/Save the new frequency/)).not.toBeInTheDocument();
	});
});
