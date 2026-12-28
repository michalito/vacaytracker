import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { describe, it, expect, vi } from 'vitest';
import type { User } from '#lib/types/index.js';
import { admin } from '#lib/stores/admin.svelte.js';
import { toast } from '#lib/stores/toast.svelte.js';
import PasswordModal from '../PasswordModal.svelte';

const alice = { id: 'u1', name: 'Alice Smith' } as User;

describe('PasswordModal', () => {
	it('sets a password that is long enough', async () => {
		const user = userEvent.setup();
		const setPassword = vi.spyOn(admin, 'setPassword').mockResolvedValue();
		render(PasswordModal, { props: { open: true, user: alice } });
		expect(await screen.findByRole('dialog')).toHaveTextContent('Alice Smith');
		const input = screen.getByLabelText(/New Password/, { selector: 'input' });

		await user.type(input, '1234567');
		await user.click(screen.getByRole('button', { name: 'Set Password' }));
		expect(screen.getByText('Password must be at least 8 characters')).toBeInTheDocument();
		expect(setPassword).not.toHaveBeenCalled();

		await user.type(input, '8');
		await user.click(screen.getByRole('button', { name: 'Set Password' }));
		expect(setPassword).toHaveBeenCalledExactlyOnceWith('u1', '12345678');
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
	});

	it('stays open and says why if it fails, and forgets the password once it is closed', async () => {
		const user = userEvent.setup();
		vi.spyOn(admin, 'setPassword').mockRejectedValue(new Error('User not found'));
		const failed = vi.spyOn(toast, 'error');
		const { rerender } = render(PasswordModal, { props: { open: true, user: alice } });
		await user.type(
			await screen.findByLabelText(/New Password/, { selector: 'input' }),
			'12345678'
		);

		await user.click(screen.getByRole('button', { name: 'Set Password' }));
		expect(failed).toHaveBeenCalledWith('Failed to set the password', 'User not found');
		expect(screen.getByLabelText(/New Password/, { selector: 'input' })).toHaveValue('12345678');

		await user.click(screen.getByRole('button', { name: 'Cancel' }));
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
		await rerender({ open: false });
		await rerender({ open: true });
		expect(await screen.findByLabelText(/New Password/, { selector: 'input' })).toHaveValue('');
	});
});
