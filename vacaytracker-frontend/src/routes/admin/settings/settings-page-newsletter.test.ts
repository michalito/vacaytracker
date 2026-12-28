import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent, type UserEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('#lib/api/admin.js', () => ({
	adminApi: { getSettings: vi.fn(), getNewsletterPreview: vi.fn() }
}));

import { adminApi } from '#lib/api/admin.js';
import type { NewsletterPreview } from '#lib/types/index.js';
import SettingsPage from './+page.svelte';

// The server makes the newsletter with the saved frequency, not with the one that is being chosen
describe('newsletter on the admin settings page', () => {
	beforeEach(() => {
		vi.mocked(adminApi.getSettings).mockResolvedValue({
			id: 'settings',
			weekendPolicy: { excludeWeekends: true, excludedDays: [0, 6] },
			newsletter: { enabled: true, frequency: 'monthly', dayOfMonth: 9, lastSentAt: null },
			defaultVacationDays: 25,
			vacationResetMonth: 1,
			updatedAt: '2026-12-01T00:00:00Z'
		});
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
		const monthly: NewsletterPreview = {
			subject: 'VacayTracker Monthly Summary',
			htmlBody: '',
			textBody: '',
			recipients: [],
			recipientCount: 0
		};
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
});
