import { render, screen, waitFor, within } from '@testing-library/svelte';
import { userEvent, type UserEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Settings } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real admin store and the real page run
vi.mock('#lib/api/admin.js', () => ({
	adminApi: {
		getSettings: vi.fn(),
		updateSettings: vi.fn(),
		sendNewsletter: vi.fn()
	}
}));

import { adminApi } from '#lib/api/admin.js';
import { admin } from '#lib/stores/admin.svelte.js';
import { toast } from '#lib/stores/toast.svelte.js';
import SettingsPage from './+page.svelte';

const stored: Settings = {
	id: 'settings',
	weekendPolicy: { excludeWeekends: true, excludedDays: [5, 6] },
	newsletter: { enabled: true, frequency: 'monthly', dayOfMonth: 9, lastSentAt: null },
	defaultVacationDays: 22,
	vacationResetMonth: 4,
	updatedAt: '2026-12-01T00:00:00Z'
};

// What another admin has made of it
const others: Settings = {
	...stored,
	defaultVacationDays: 30,
	vacationResetMonth: 7,
	weekendPolicy: { excludeWeekends: true, excludedDays: [0, 6] },
	newsletter: { ...stored.newsletter, dayOfMonth: 2 }
};

const daysInput = () => screen.getByLabelText('Default Vacation Days');
const saveButton = () => screen.getByRole('button', { name: 'Save Changes' });

// Without a layout, Bits does not show the options
const options = () => screen.findAllByRole('option', { hidden: true });

async function chooseDay(user: UserEvent, day: number) {
	await user.click(screen.getByLabelText('Day of Month'));
	await user.click((await options())[day - 1]);
	await waitFor(() => expect(screen.queryAllByRole('option', { hidden: true })).toEqual([]));
}

async function load(settings: Settings) {
	vi.mocked(adminApi.getSettings).mockResolvedValue(settings);
	await admin.fetchSettings({ force: true });
}

describe('admin settings page', () => {
	beforeEach(async () => {
		vi.clearAllMocks();
		vi.spyOn(console, 'error').mockImplementation(() => {});
		await load(stored);
		render(SettingsPage);
	});

	it('has nothing to save after an edit was undone', async () => {
		const user = userEvent.setup();

		await user.click(screen.getByRole('checkbox', { name: 'Friday' }));
		expect(saveButton()).toBeEnabled();
		await user.click(screen.getByRole('checkbox', { name: 'Friday' }));
		expect(saveButton()).toBeDisabled();
	});

	it('keeps edits when sending the newsletter loads the settings again', async () => {
		const user = userEvent.setup();
		await user.clear(daysInput());
		await user.type(daysInput(), '28');
		vi.mocked(adminApi.sendNewsletter).mockResolvedValue({
			success: true,
			recipientCount: 1,
			message: 'On its way'
		});
		vi.mocked(adminApi.getSettings).mockResolvedValue({
			...stored,
			newsletter: { ...stored.newsletter, lastSentAt: '2026-12-28T12:00:00Z' }
		});

		await user.click(screen.getByRole('button', { name: 'Send Now' }));

		expect(await screen.findByText(/December 28, 2026/)).toBeInTheDocument();
		expect(adminApi.sendNewsletter).toHaveBeenCalledWith('monthly');
		expect(daysInput()).toHaveValue(28);
	});

	// It changes everybody's balance
	it('asks before it changes the vacation year', async () => {
		const user = userEvent.setup();
		const month = screen.getByLabelText('Vacation Year Starts In');
		await user.click(month);
		await user.click((await options())[9]);
		vi.mocked(adminApi.updateSettings).mockResolvedValue({ ...stored, vacationResetMonth: 10 });
		vi.mocked(adminApi.getSettings).mockResolvedValue({ ...stored, vacationResetMonth: 10 });

		await user.click(saveButton());
		expect(await screen.findByRole('alertdialog')).toHaveTextContent('will start on 1 October');
		await user.click(screen.getByRole('button', { name: 'Cancel' }));
		await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
		expect(adminApi.updateSettings).not.toHaveBeenCalled();
		expect(month).toHaveTextContent('October');

		await user.click(saveButton());
		const dialog = await screen.findByRole('alertdialog');
		await user.click(within(dialog).getByRole('button', { name: 'Save Changes' }));
		expect(adminApi.updateSettings).toHaveBeenCalledExactlyOnceWith({ vacationResetMonth: 10 });
		await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
		expect(saveButton()).toBeDisabled();
	});

	it('only offers the days that every month has', async () => {
		await userEvent.setup().click(screen.getByLabelText('Day of Month'));

		const days = await options();
		expect(days.map((day) => day.textContent.trim())).toEqual(
			Array.from({ length: 28 }, (_, index) => String(index + 1))
		);
	});

	it('shows what others have changed, and keeps the edits', async () => {
		const user = userEvent.setup();
		await user.clear(daysInput());
		await user.type(daysInput(), '28');

		await load(others);
		await waitFor(() =>
			expect(screen.getByLabelText('Vacation Year Starts In')).toHaveTextContent('July')
		);
		expect(screen.getByRole('checkbox', { name: 'Friday' })).not.toBeChecked();
		expect(screen.getByLabelText('Day of Month')).toHaveTextContent('2');
		expect(daysInput()).toHaveValue(28);

		await chooseDay(user, 28);
		await load(stored);
		await waitFor(() =>
			expect(screen.getByLabelText('Vacation Year Starts In')).toHaveTextContent('April')
		);
		expect(screen.getByLabelText('Day of Month')).toHaveTextContent('28');
	});

	it('only sends the edits, so that the changes of others stay', async () => {
		const user = userEvent.setup();
		await load(others);
		await user.clear(daysInput());
		await user.type(daysInput(), '28');
		await chooseDay(user, 28);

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

		await waitFor(() => expect(daysInput()).toBeEnabled());
		expect(adminApi.updateSettings).toHaveBeenCalledExactlyOnceWith({
			defaultVacationDays: 28,
			newsletter: { dayOfMonth: 28 }
		});
		expect(daysInput()).toHaveValue(28);
		expect(saveButton()).toBeDisabled();
	});

	it('keeps the changes that were refused, to try again', async () => {
		const user = userEvent.setup();
		const error = vi.spyOn(toast, 'error');
		await user.clear(daysInput());
		await user.type(daysInput(), '28');
		await chooseDay(user, 28);
		vi.mocked(adminApi.updateSettings).mockRejectedValue(new Error('Not today'));

		await user.click(saveButton());
		expect(error).toHaveBeenCalledWith('Failed to save settings', 'Not today');
		expect(daysInput()).toHaveValue(28);
		await user.click(saveButton());

		expect(adminApi.updateSettings).toHaveBeenCalledTimes(2);
		expect(adminApi.updateSettings).toHaveBeenLastCalledWith({
			defaultVacationDays: 28,
			newsletter: { dayOfMonth: 28 }
		});
	});
});
