import { render, screen, waitFor, within } from '@testing-library/svelte';
import { userEvent, type UserEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('#lib/api/admin.js', () => ({
	adminApi: { getSettings: vi.fn(), getNewsletterPreview: vi.fn(), sendNewsletter: vi.fn() }
}));

import { adminApi } from '#lib/api/admin.js';
import { ApiException } from '#lib/api/client.js';
import { admin } from '#lib/stores/admin.svelte.js';
import { toast } from '#lib/stores/toast.svelte.js';
import type { NewsletterPreview, Settings } from '#lib/types/index.js';
import SettingsPage from './+page.svelte';

// The server makes the newsletter with the saved frequency, not with the one that is being chosen
describe('newsletter on the admin settings page', () => {
	const settings: Settings = {
		id: 'settings',
		weekendPolicy: { excludeWeekends: true, excludedDays: [0, 6] },
		newsletter: { enabled: true, frequency: 'monthly', dayOfMonth: 9, lastSentAt: null },
		defaultVacationDays: 25,
		vacationResetMonth: 1,
		updatedAt: '2026-12-01T00:00:00Z'
	};
	const monthly: NewsletterPreview = {
		frequency: 'monthly',
		subject: 'VacayTracker Monthly Summary',
		htmlBody: '',
		textBody: '',
		recipients: [],
		recipientCount: 0
	};

	beforeEach(async () => {
		vi.clearAllMocks();
		vi.mocked(adminApi.getSettings).mockResolvedValue(settings);
		await admin.fetchSettings({ force: true });
	});

	const choose = async (user: UserEvent, frequency: string) => {
		await user.click(await screen.findByLabelText('Frequency'));
		// Without a layout, Bits does not show the options, so they have no accessible name
		const options = await screen.findAllByRole('option', { hidden: true });
		await user.click(options.find((option) => option.textContent.trim() === frequency)!);
	};
	const buttons = () => {
		const heading = screen.getByRole('heading', { name: 'Newsletter Settings' });
		const inHeader = [...heading.closest('div')!.parentElement!.querySelectorAll('button')];
		return ['Preview', 'Send Now'].map((name) =>
			inHeader.find((button) => button.textContent.trim() === name)!
		);
	};

	it('can only be sent and previewed with the saved frequency', async () => {
		const user = userEvent.setup();
		render(SettingsPage);
		await screen.findByLabelText('Frequency');
		for (const button of buttons()) expect(button).toBeEnabled();

		await choose(user, 'Weekly');
		for (const button of buttons()) expect(button).toBeDisabled();
		expect(screen.getByText(/Save the new frequency/)).toBeInTheDocument();

		await choose(user, 'Monthly');
		for (const button of buttons()) expect(button).toBeEnabled();
		expect(screen.queryByText(/Save the new frequency/)).not.toBeInTheDocument();
	});

	it('does not show a preview that was made with another frequency', async () => {
		const user = userEvent.setup();
		const answers: ((preview: NewsletterPreview) => void)[] = [];
		vi.mocked(adminApi.getNewsletterPreview).mockImplementation(
			() => new Promise((resolve) => answers.push(resolve))
		);
		render(SettingsPage);
		await screen.findByLabelText('Frequency');

		await user.click(buttons()[0]);
		await choose(user, 'Weekly');
		answers[0](monthly);
		await choose(user, 'Monthly');
		await waitFor(() => expect(buttons()[0]).toBeEnabled());
		expect(screen.queryByRole('dialog')).not.toBeInTheDocument();

		await user.click(buttons()[0]);
		answers[1](monthly);
		expect(await screen.findByRole('dialog')).toHaveTextContent('VacayTracker Monthly Summary');
	});

	it('never sends another newsletter than the one in the preview', async () => {
		const user = userEvent.setup();
		const error = vi.spyOn(toast, 'error');
		vi.mocked(adminApi.getNewsletterPreview).mockResolvedValue(monthly);
		vi.mocked(adminApi.sendNewsletter).mockRejectedValue(
			new ApiException('FREQUENCY_CHANGED', 'It is a weekly one by now', 409)
		);
		render(SettingsPage);
		await screen.findByLabelText('Frequency');
		await user.click(buttons()[0]);
		const dialog = await screen.findByRole('dialog');

		// Another admin has changed the frequency, and the page finds out
		vi.mocked(adminApi.getSettings).mockResolvedValue({
			...settings,
			newsletter: { ...settings.newsletter, frequency: 'weekly' }
		});
		await admin.fetchSettings({ force: true });
		await user.click(within(dialog).getByRole('button', { name: 'Send Now' }));

		expect(adminApi.sendNewsletter).toHaveBeenCalledExactlyOnceWith('monthly');
		expect(error).toHaveBeenCalledWith(
			'Failed to send the newsletter',
			'It is a weekly one by now'
		);
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

		// What the page shows now can be sent
		await waitFor(() => expect(buttons()[1]).toBeEnabled());
		await user.click(buttons()[1]);
		expect(adminApi.sendNewsletter).toHaveBeenLastCalledWith('weekly');
	});
});
