import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiException } from '#lib/api/client.js';
import { mockBalance } from '#lib/__mocks__/balance.js';
import type { ManagedUser } from '#lib/types/index.js';

vi.mock('#lib/stores/admin.svelte.js', () => ({
	admin: { setDaysLeft: vi.fn() }
}));

import { admin } from '#lib/stores/admin.svelte.js';
import { toast } from '#lib/stores/toast.svelte.js';
import BalanceEditor from '../BalanceEditor.svelte';

const alice: ManagedUser = {
	id: 'u1',
	email: 'alice@example.com',
	name: 'Alice Smith',
	role: 'employee',
	yearlyDays: null,
	balance: mockBalance({ used: 5, pending: 3 }),
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
};

async function startEdit(balance = alice.balance) {
	const user = userEvent.setup();
	const { rerender } = render(BalanceEditor, { props: { user: { ...alice, balance } } });
	await user.click(screen.getByRole('button', { name: 'Edit balance for Alice Smith' }));
	return {
		user,
		input: screen.getByRole('spinbutton', { name: 'Days left for Alice Smith' }),
		save: () => user.click(screen.getByRole('button', { name: 'Save balance for Alice Smith' })),
		/** The list is reloaded in the background */
		reload: (left: number) =>
			rerender({ user: { ...alice, balance: mockBalance({ used: 25 - left }) } })
	};
}

async function enter(value: string) {
	const { user, input, save } = await startEdit();
	await user.clear(input);
	if (value) await user.type(input, value);
	await save();
}

describe('BalanceEditor', () => {
	beforeEach(() => {
		toast.dismissAll();
		vi.mocked(admin.setDaysLeft).mockReset().mockResolvedValue(alice);
	});

	it('saves a new balance, including zero', async () => {
		await enter('0');

		expect(admin.setDaysLeft).toHaveBeenCalledWith('u1', 0, 20);
		await waitFor(() => expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument());
	});

	it.each(['', '-1', '366', '1.5'])('refuses "%s" without calling the API', async (value) => {
		await enter(value);

		expect(admin.setDaysLeft).not.toHaveBeenCalled();
		expect(toast.toasts[0].description).toBe('Enter a whole number between 0 and 365');
		expect(screen.getByRole('spinbutton')).toHaveAttribute('aria-invalid', 'true');
	});

	it('shows what is left of the vacation year, before pending requests are approved', () => {
		const { container } = render(BalanceEditor, { props: { user: alice } });

		expect(container).toHaveTextContent('20 of 25 days left');
	});

	// More was approved than there is by now. There is nothing wrong with leaving it like that.
	it('closes on an unchanged negative number', async () => {
		const { input, save } = await startEdit(mockBalance({ total: 3, used: 5 }));
		expect(input).toHaveValue(-2);

		await save();

		expect(toast.toasts).toEqual([]);
		expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument();
		expect(admin.setDaysLeft).not.toHaveBeenCalled();
	});

	it('does not write back an old balance that nobody edited', async () => {
		const { save, reload } = await startEdit();

		await reload(17);
		await save();

		expect(admin.setDaysLeft).not.toHaveBeenCalled();
		expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument();
		expect(screen.getByText('17')).toBeInTheDocument();
	});

	it.each(['a double click', 'a held Enter key'])(
		'does not replace a balance that changed during the edit because of %s',
		async (repeat) => {
			vi.mocked(admin.setDaysLeft).mockRejectedValueOnce(
				new ApiException('BALANCE_CHANGED', 'changed to 17', 409, { current: 17 })
			);
			const { user, input, save } = await startEdit();
			await user.clear(input);
			await user.type(input, '22');

			if (repeat === 'a double click') {
				await save();
				await save();
			} else {
				await user.keyboard('{Enter>5/}');
			}

			expect(vi.mocked(admin.setDaysLeft).mock.calls).toEqual([['u1', 22, 20]]);
			expect(toast.toasts).toMatchObject([{ type: 'error', description: 'changed to 17' }]);
		}
	);

	it('replaces a balance that changed during the edit when it is entered again', async () => {
		vi.mocked(admin.setDaysLeft).mockRejectedValueOnce(
			new ApiException('BALANCE_CHANGED', 'changed to 17', 409, { current: 17 })
		);
		const { user, input, save, reload } = await startEdit();
		await reload(17);
		await user.clear(input);
		await user.type(input, '22');

		await save();
		expect(admin.setDaysLeft).toHaveBeenLastCalledWith('u1', 22, 20);
		expect(toast.toasts[0].description).toBe('changed to 17');
		expect(input).toHaveValue(17);

		await user.clear(input);
		await user.type(input, '22');
		await save();
		expect(admin.setDaysLeft).toHaveBeenLastCalledWith('u1', 22, 17);
		await waitFor(() => expect(input).not.toBeInTheDocument());
	});

	it('shows why saving failed and keeps the number', async () => {
		vi.mocked(admin.setDaysLeft).mockRejectedValue(new Error('User not found'));

		await enter('7');

		await waitFor(() => expect(toast.toasts[0]?.description).toBe('User not found'));
		expect(screen.getByRole('spinbutton')).toHaveValue(7);
	});
});
