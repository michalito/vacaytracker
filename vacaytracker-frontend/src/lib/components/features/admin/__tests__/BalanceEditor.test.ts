import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiException } from '#lib/api/client.js';
import type { User } from '#lib/types/index.js';

vi.mock('#lib/stores/admin.svelte.js', () => ({
	admin: { updateBalance: vi.fn() }
}));

import { admin } from '#lib/stores/admin.svelte.js';
import { toast } from '#lib/stores/toast.svelte.js';
import BalanceEditor from '../BalanceEditor.svelte';

const alice: User = {
	id: 'u1',
	email: 'alice@example.com',
	name: 'Alice Smith',
	role: 'employee',
	vacationBalance: 20,
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true }
};

async function startEdit() {
	const user = userEvent.setup();
	const { rerender } = render(BalanceEditor, { props: { user: alice } });
	await user.click(screen.getByRole('button', { name: 'Edit balance for Alice Smith' }));
	return {
		user,
		input: screen.getByRole('spinbutton', { name: 'Vacation balance for Alice Smith' }),
		save: () => user.click(screen.getByRole('button', { name: 'Save balance for Alice Smith' })),
		/** The list is reloaded in the background */
		reload: (vacationBalance: number) => rerender({ user: { ...alice, vacationBalance } })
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
		vi.mocked(admin.updateBalance).mockReset().mockResolvedValue(alice);
	});

	it('saves a new balance, including zero', async () => {
		await enter('0');

		expect(admin.updateBalance).toHaveBeenCalledWith('u1', 0, 20);
		await waitFor(() => expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument());
	});

	it.each(['', '-1', '366', '1.5'])('refuses "%s" without calling the API', async (value) => {
		await enter(value);

		expect(admin.updateBalance).not.toHaveBeenCalled();
		expect(toast.toasts[0].description).toBe('Enter a whole number between 0 and 365');
		expect(screen.getByRole('spinbutton')).toHaveAttribute('aria-invalid', 'true');
	});

	it('does not write back an old balance that nobody edited', async () => {
		const { save, reload } = await startEdit();

		await reload(17);
		await save();

		expect(admin.updateBalance).not.toHaveBeenCalled();
		expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument();
		expect(screen.getByText('17')).toBeInTheDocument();
	});

	it.each(['a double click', 'a held Enter key'])(
		'does not replace a balance that changed during the edit because of %s',
		async (repeat) => {
			vi.mocked(admin.updateBalance).mockRejectedValueOnce(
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

			expect(vi.mocked(admin.updateBalance).mock.calls).toEqual([['u1', 22, 20]]);
			expect(toast.toasts).toMatchObject([{ type: 'error', description: 'changed to 17' }]);
		}
	);

	it('replaces a balance that changed during the edit when it is entered again', async () => {
		vi.mocked(admin.updateBalance).mockRejectedValueOnce(
			new ApiException('BALANCE_CHANGED', 'changed to 17', 409, { current: 17 })
		);
		const { user, input, save, reload } = await startEdit();
		await reload(17);
		await user.clear(input);
		await user.type(input, '22');

		await save();
		expect(admin.updateBalance).toHaveBeenLastCalledWith('u1', 22, 20);
		expect(toast.toasts[0].description).toBe('changed to 17');
		expect(input).toHaveValue(17);

		await user.clear(input);
		await user.type(input, '22');
		await save();
		expect(admin.updateBalance).toHaveBeenLastCalledWith('u1', 22, 17);
		await waitFor(() => expect(input).not.toBeInTheDocument());
	});

	it('shows why saving failed and keeps the number', async () => {
		vi.mocked(admin.updateBalance).mockRejectedValue(new Error('User not found'));

		await enter('7');

		await waitFor(() => expect(toast.toasts[0]?.description).toBe('User not found'));
		expect(screen.getByRole('spinbutton')).toHaveValue(7);
	});
});
