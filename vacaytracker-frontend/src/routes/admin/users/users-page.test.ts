import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ManagedUser, Settings } from '#lib/types/index.js';

// Only the HTTP layer is mocked: the real admin store (and its cache) and the real page run
vi.mock('#lib/api/admin.js', () => ({
	adminApi: { listUsers: vi.fn(), getSettings: vi.fn() }
}));

import { mockBalance, mockYear } from '#lib/__mocks__/balance.js';
import { adminApi } from '#lib/api/admin.js';
import { auth } from '#lib/stores/auth.svelte.js';
import UsersPage from './+page.svelte';

function makeUser(id: string, name: string, role: ManagedUser['role']): ManagedUser {
	return {
		id,
		name,
		role,
		email: `${id}@example.com`,
		yearlyDays: null,
		balance: mockBalance({ used: 5 }),
		emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
	};
}

const everyone = [makeUser('u1', 'Alice Smith', 'employee'), makeUser('u2', 'Bob Jones', 'admin')];

async function chooseRole(label: string) {
	const user = userEvent.setup();
	await user.click(screen.getByRole('combobox', { name: 'Filter by role' }));
	// jsdom never finishes floating-ui positioning, so options stay `visibility: hidden` and get
	// an empty accessible name; match on text content instead
	const option = await waitFor(() => {
		const match = screen
			.getAllByRole('option', { hidden: true })
			.find((el) => el.textContent?.trim() === label);
		if (!match) throw new Error(`No "${label}" option`);
		return match;
	});
	await user.click(option);
}

describe('admin users page', () => {
	beforeEach(() => {
		vi.mocked(adminApi.listUsers).mockImplementation(async (params) => {
			const users = params?.role ? everyone.filter((u) => u.role === params.role) : everyone;
			return {
				users,
				pagination: { page: 1, limit: 10, total: users.length, totalPages: 1 },
				vacationYear: mockYear,
				totalBalance: 0
			};
		});
		vi.mocked(adminApi.getSettings).mockRejectedValue(new Error('not needed here'));
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it('shows everyone again after filtering by role and switching back to All Roles', async () => {
		render(UsersPage);
		expect(await screen.findByText('Alice Smith')).toBeInTheDocument();

		await chooseRole('Admin');
		await waitFor(() => expect(screen.queryByText('Alice Smith')).not.toBeInTheDocument());
		expect(adminApi.listUsers).toHaveBeenLastCalledWith(expect.objectContaining({ role: 'admin' }));

		await chooseRole('All Roles');
		expect(await screen.findByText('Alice Smith')).toBeInTheDocument();
		expect(screen.getByText('Bob Jones')).toBeInTheDocument();
		expect(adminApi.listUsers).toHaveBeenLastCalledWith(
			expect.objectContaining({ role: undefined })
		);
	});

	it('offers a new password for everyone but oneself', async () => {
		vi.spyOn(auth, 'user', 'get').mockReturnValue(everyone[1]);
		const user = userEvent.setup();
		render(UsersPage);

		await user.click(
			await screen.findByRole('button', { name: 'Set a new password for Alice Smith' })
		);
		expect(await screen.findByRole('dialog', { name: 'Set New Password' })).toHaveTextContent(
			'Alice Smith'
		);
		expect(
			screen.queryByRole('button', { name: 'Set a new password for Bob Jones', hidden: true })
		).not.toBeInTheDocument();
	});

	it('asks for the same list and the default days again when a new day begins', async () => {
		vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
		vi.setSystemTime(new Date(2030, 11, 31, 23, 58));
		const serveDefault = (defaultVacationDays: number) =>
			vi.mocked(adminApi.getSettings).mockResolvedValue({ defaultVacationDays } as Settings);
		serveDefault(25);
		render(UsersPage);
		await chooseRole('Admin');
		await waitFor(() => expect(screen.queryByText('Alice Smith')).not.toBeInTheDocument());
		const callsBefore = vi.mocked(adminApi.listUsers).mock.calls.length;

		const user = userEvent.setup();
		await user.click(screen.getByRole('button', { name: 'Add User' }));
		const yearlyDays = await screen.findByLabelText('Vacation Days per Year');
		expect(yearlyDays).toHaveAttribute('placeholder', 'Company default (25)');

		serveDefault(20);
		vi.advanceTimersByTime(5 * 60 * 1000);

		await waitFor(() => expect(adminApi.listUsers).toHaveBeenCalledTimes(callsBefore + 1));
		expect(adminApi.listUsers).toHaveBeenLastCalledWith(expect.objectContaining({ role: 'admin' }));
		await waitFor(() => expect(yearlyDays).toHaveAttribute('placeholder', 'Company default (20)'));

		// An old number would be wrong if it has changed
		vi.mocked(adminApi.getSettings).mockRejectedValue(new Error('offline'));
		vi.spyOn(console, 'error').mockImplementation(() => {});
		vi.advanceTimersByTime(15 * 60 * 1000);
		await waitFor(() => expect(yearlyDays).toHaveAttribute('placeholder', 'Company default'));
	});

	it('does not refetch on every keystroke in the search box', async () => {
		const user = userEvent.setup();
		render(UsersPage);
		await screen.findByText('Alice Smith');
		const callsAfterLoad = vi.mocked(adminApi.listUsers).mock.calls.length;

		await user.type(screen.getByRole('searchbox', { name: 'Search users' }), 'bob');
		expect(adminApi.listUsers).toHaveBeenCalledTimes(callsAfterLoad);

		await user.keyboard('{Enter}');
		await waitFor(() =>
			expect(adminApi.listUsers).toHaveBeenLastCalledWith(
				expect.objectContaining({ search: 'bob' })
			)
		);
	});
});
