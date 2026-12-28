import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Settings } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real admin store and the real page run
vi.mock('#lib/api/admin.js', () => ({
	adminApi: {
		getSettings: vi.fn(),
		updateSettings: vi.fn(),
		sendNewsletter: vi.fn(),
		resetAllBalances: vi.fn()
	}
}));

import { adminApi } from '#lib/api/admin.js';
import { ApiException } from '#lib/api/client.js';
import { admin } from '#lib/stores/admin.svelte.js';
import { toast } from '#lib/stores/toast.svelte.js';
import SettingsPage from './+page.svelte';

// Different from every default, so that a made-up value cannot pass for a loaded one
const stored: Settings = {
	id: 'settings',
	weekendPolicy: { excludeWeekends: true, excludedDays: [5, 6] },
	newsletter: { enabled: true, frequency: 'monthly', dayOfMonth: 9, lastSentAt: null },
	defaultVacationDays: 22,
	vacationResetMonth: 4,
	updatedAt: '2026-12-01T00:00:00Z'
};

const daysInput = () => screen.getByLabelText('Default Vacation Days');
const saveButton = () => screen.getByRole('button', { name: 'Save Changes' });

describe('admin settings page', () => {
	beforeEach(() => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
	});

	it('only shows and saves what was loaded, and keeps edits until they are saved', async () => {
		const user = userEvent.setup();
		const error = vi.spyOn(toast, 'error');

		// Without the saved settings there is nothing to edit
		vi.mocked(adminApi.getSettings).mockRejectedValue(new Error('offline'));
		render(SettingsPage);
		expect(await screen.findByRole('alert')).toHaveTextContent('The settings could not be loaded');
		expect(screen.queryByLabelText('Default Vacation Days')).not.toBeInTheDocument();
		expect(document.querySelector('.skeleton-shimmer')).not.toBeInTheDocument();
		expect(saveButton()).toBeDisabled();

		vi.mocked(adminApi.getSettings).mockResolvedValue(stored);
		await user.click(screen.getByRole('button', { name: 'Try again' }));
		expect(await screen.findByLabelText('Default Vacation Days')).toHaveValue(22);
		expect(screen.queryByRole('alert')).not.toBeInTheDocument();
		expect(screen.getByLabelText('Vacation Reset Month')).toHaveTextContent('April');
		expect(screen.getByRole('checkbox', { name: 'Friday' })).toBeChecked();
		expect(screen.getByRole('checkbox', { name: 'Sunday' })).not.toBeChecked();
		expect(screen.getByLabelText('Day of Month')).toHaveTextContent('9');
		expect(saveButton()).toBeDisabled();

		// Undoing an edit leaves nothing to save
		await user.click(screen.getByRole('checkbox', { name: 'Friday' }));
		expect(saveButton()).toBeEnabled();
		await user.click(screen.getByRole('checkbox', { name: 'Friday' }));
		expect(saveButton()).toBeDisabled();

		// Sending the newsletter loads the settings again
		await user.clear(daysInput());
		await user.type(daysInput(), '28');
		vi.mocked(adminApi.sendNewsletter).mockResolvedValue({
			success: true,
			recipientCount: 1,
			message: 'On its way'
		});
		const sent = {
			...stored,
			newsletter: { ...stored.newsletter, lastSentAt: '2026-12-28T12:00:00Z' }
		};
		vi.mocked(adminApi.getSettings).mockResolvedValue(sent);
		await user.click(screen.getByRole('button', { name: 'Send Now' }));
		expect(await screen.findByText(/December 28, 2026/)).toBeInTheDocument();
		expect(daysInput()).toHaveValue(28);

		// The server resets to the saved number of days, not to the edit
		await user.click(screen.getByRole('button', { name: 'Reset All Balances' }));
		expect(await screen.findByRole('alertdialog')).toHaveTextContent('22 days');

		// Another admin has changed several settings, and the page loads them while the dialog is open.
		// The number in the dialog must not change just before it is confirmed.
		const others: Settings = {
			...sent,
			defaultVacationDays: 30,
			vacationResetMonth: 7,
			weekendPolicy: { excludeWeekends: true, excludedDays: [0, 6] },
			newsletter: { ...sent.newsletter, dayOfMonth: 2 }
		};
		vi.mocked(adminApi.getSettings).mockResolvedValue(others);
		await admin.fetchSettings({ force: true });
		expect(await screen.findByText(/saved default \(30 days\)/)).toBeInTheDocument();
		expect(screen.getByRole('alertdialog')).toHaveTextContent('22 days');
		vi.mocked(adminApi.resetAllBalances).mockRejectedValue(
			new ApiException('DEFAULT_CHANGED', 'The default has changed', 409, { current: 30 })
		);
		await user.click(screen.getByRole('button', { name: 'Reset Balances' }));
		expect(adminApi.resetAllBalances).toHaveBeenCalledWith(22);
		expect(error).toHaveBeenCalledWith('Failed to reset balances', 'The default has changed');

		// The new number needs a new confirmation
		await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
		await user.click(screen.getByRole('button', { name: 'Reset All Balances' }));
		expect(await screen.findByRole('alertdialog')).toHaveTextContent('30 days');
		await user.click(screen.getByRole('button', { name: 'Cancel' }));
		await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
		expect(adminApi.resetAllBalances).toHaveBeenCalledTimes(1);

		// The form keeps the edit and shows the other changes
		expect(daysInput()).toHaveValue(28);
		expect(screen.getByLabelText('Vacation Reset Month')).toHaveTextContent('July');
		expect(screen.getByRole('checkbox', { name: 'Friday' })).not.toBeChecked();
		expect(screen.getByLabelText('Day of Month')).toHaveTextContent('2');

		// Only the days that every month has can be chosen. Without a layout, Bits does not show them.
		await user.click(screen.getByLabelText('Day of Month'));
		const days = await screen.findAllByRole('option', { hidden: true });
		expect(days.map((day) => day.textContent.trim())).toEqual(
			Array.from({ length: 28 }, (_, index) => String(index + 1))
		);
		await user.click(days[27]);

		// A refused change stays in the form, with the reason
		vi.mocked(adminApi.updateSettings).mockRejectedValueOnce(new Error('Not today'));
		await user.click(saveButton());
		expect(error).toHaveBeenCalledWith('Failed to save settings', 'Not today');
		expect(daysInput()).toHaveValue(28);

		// Only the edits are sent, so that the other changes stay
		const changed = {
			...others,
			defaultVacationDays: 28,
			newsletter: { ...others.newsletter, dayOfMonth: 28 }
		};
		const answer = Promise.withResolvers<Settings>();
		vi.mocked(adminApi.updateSettings).mockReturnValue(answer.promise);
		vi.mocked(adminApi.getSettings).mockResolvedValue(changed);
		await user.click(saveButton());
		expect(daysInput()).toBeDisabled();
		expect(screen.getByRole('checkbox', { name: 'Sunday' })).toBeDisabled();
		answer.resolve(changed);
		expect(adminApi.updateSettings).toHaveBeenCalledTimes(2);
		expect(adminApi.updateSettings).toHaveBeenLastCalledWith({
			defaultVacationDays: 28,
			newsletter: { dayOfMonth: 28 }
		});
		expect(await screen.findByText(/saved default \(28 days\)/)).toBeInTheDocument();
		await waitFor(() => expect(daysInput()).toBeEnabled());
		expect(daysInput()).toHaveValue(28);
		expect(saveButton()).toBeDisabled();
	});
});
