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

const balanceChanged = new ApiException('BALANCE_CHANGED', 'changed to 17', 409, {
	from: '2026-01-01',
	left: 17
});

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

		expect(admin.setDaysLeft).toHaveBeenCalledWith('u1', 0, alice.balance);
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
			vi.mocked(admin.setDaysLeft).mockRejectedValueOnce(balanceChanged);
			const { user, input, save } = await startEdit();
			await user.clear(input);
			await user.type(input, '22');

			if (repeat === 'a double click') {
				await save();
				await save();
			} else {
				await user.keyboard('{Enter>5/}');
				expect(input).toBeInTheDocument(); // not closed: the admin has to see the 17
			}

			expect(vi.mocked(admin.setDaysLeft).mock.calls).toEqual([['u1', 22, alice.balance]]);
			expect(toast.toasts).toMatchObject([{ type: 'error', description: 'changed to 17' }]);
		}
	);

	it('replaces a balance that changed during the edit when it is entered again', async () => {
		vi.mocked(admin.setDaysLeft).mockRejectedValueOnce(balanceChanged);
		const { user, input, save, reload } = await startEdit();
		await reload(17);
		await user.clear(input);
		await user.type(input, '22');

		await save();
		expect(admin.setDaysLeft).toHaveBeenLastCalledWith('u1', 22, alice.balance);
		expect(toast.toasts[0].description).toBe('changed to 17');
		expect(input).toHaveValue(17);

		await user.clear(input);
		await user.type(input, '22');
		await save();
		expect(admin.setDaysLeft).toHaveBeenLastCalledWith('u1', 22, balanceChanged.details);
		await waitFor(() => expect(input).not.toBeInTheDocument());
	});

	describe('focus', () => {
		const editButton = () => screen.queryByRole('button', { name: 'Edit balance for Alice Smith' });

		it('starts in the field, with the number selected', async () => {
			const { user, input } = await startEdit();
			expect(input).toHaveFocus();

			await user.keyboard('12{Enter>5/}');

			expect(admin.setDaysLeft).toHaveBeenCalledExactlyOnceWith('u1', 12, alice.balance);
			await waitFor(() => expect(editButton()).toHaveFocus());
		});

		it.each(['{Enter}', '{Enter>5/}', '{Escape}'])(
			'returns to the edit button after %s',
			async (key) => {
				const { user } = await startEdit();

				await user.keyboard(key);

				expect(editButton()).toHaveFocus();
				expect(admin.setDaysLeft).not.toHaveBeenCalled();
			}
		);

		it('stays where it is before an edit, and when the user has moved on', async () => {
			render(BalanceEditor, { props: { user: { ...alice, id: 'u2', name: 'Bob Jones' } } });
			expect(document.body).toHaveFocus();
			const answer = Promise.withResolvers<ManagedUser>();
			vi.mocked(admin.setDaysLeft).mockReturnValue(answer.promise);
			const { user } = await startEdit();
			await user.keyboard('12{Enter}');

			const other = screen.getByRole('button', { name: 'Edit balance for Bob Jones' });
			other.focus();
			answer.resolve(alice);

			await waitFor(() => expect(editButton()).toBeInTheDocument());
			expect(other).toHaveFocus();
		});
	});

	it('is locked while the number is being saved', async () => {
		const answer = Promise.withResolvers<ManagedUser>();
		vi.mocked(admin.setDaysLeft).mockReturnValue(answer.promise);
		const { user, input } = await startEdit();
		await user.keyboard('12{Enter}');

		expect(input).toBeDisabled();
		for (const button of screen.getAllByRole('button')) expect(button).toBeDisabled();

		answer.reject(new Error('offline'));
		await waitFor(() => expect(input).toBeEnabled());
		expect(input).toHaveValue(12);
	});

	// The page may still show the old year, if it could not be reloaded
	it('does not go on with the balance of a new vacation year', async () => {
		vi.mocked(admin.setDaysLeft).mockRejectedValue(
			new ApiException('BALANCE_CHANGED', 'another year', 409, { from: '2027-01-01', left: 25 })
		);

		await enter('12');

		await waitFor(() => expect(toast.toasts[0]?.description).toBe('another year'));
		expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument();
	});

	it('shows why saving failed and keeps the number', async () => {
		vi.mocked(admin.setDaysLeft).mockRejectedValue(new Error('User not found'));

		await enter('7');

		await waitFor(() => expect(toast.toasts[0]?.description).toBe('User not found'));
		expect(screen.getByRole('spinbutton')).toHaveValue(7);
	});
});
