import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { ApiException } from '#lib/api/client.js';
import type { User } from '#lib/types/index.js';

vi.mock('#lib/stores/admin.svelte.js', () => ({
	admin: { createUser: vi.fn(), updateUser: vi.fn() }
}));

import { admin } from '#lib/stores/admin.svelte.js';
import UserModal from '../UserModal.svelte';
import UserModalHarness from './UserModalHarness.svelte';

const alice: User = {
	id: 'u1',
	email: 'alice@example.com',
	name: 'Alice Smith',
	role: 'employee',
	vacationBalance: 20,
	startDate: '2024-03-01',
	createdAt: '2024-03-01T00:00:00Z',
	updatedAt: '2024-03-01T00:00:00Z'
} as User;

function nameInput() {
	return screen.findByPlaceholderText<HTMLInputElement>('John Doe');
}

function balanceInput() {
	return screen.findByLabelText<HTMLInputElement>('Vacation Balance');
}

describe('UserModal', () => {
	beforeEach(() => {
		vi.mocked(admin.createUser)
			.mockReset()
			.mockResolvedValue(undefined as never);
		vi.mocked(admin.updateUser)
			.mockReset()
			.mockResolvedValue(undefined as never);
	});

	it('reports onClosed when cancelled', async () => {
		const user = userEvent.setup();
		const onClosed = vi.fn();
		render(UserModal, { props: { open: true, user: null, onClosed } });

		await user.click(await screen.findByRole('button', { name: 'Cancel' }));

		await waitFor(() => expect(onClosed).toHaveBeenCalledTimes(1));
	});

	it('discards unsaved edits when the same user is opened again', async () => {
		const user = userEvent.setup();
		// The harness only notifies props whose value changed, like the users page
		const { rerender } = render(UserModalHarness, { props: { open: true, user: alice } });

		const input = await nameInput();
		await user.clear(input);
		await user.type(input, 'Unsaved Edit');
		await user.click(screen.getByRole('button', { name: 'Cancel' }));
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

		// Same user object, only `open` toggles, exactly like the users page does
		await rerender({ open: false });
		await rerender({ open: true });
		expect((await nameInput()).value).toBe('Alice Smith');
	});

	it('opens an empty create form with the company default balance after an edit', async () => {
		const user = userEvent.setup();
		const { rerender } = render(UserModalHarness, {
			props: { open: true, user: alice, defaultVacationDays: 30 }
		});
		await user.click(await screen.findByRole('button', { name: 'Cancel' }));
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

		await rerender({ open: false });
		await rerender({ user: null, open: true });

		expect(await screen.findByRole('dialog', { name: 'Create User' })).toBeInTheDocument();
		expect((await nameInput()).value).toBe('');
		expect((await balanceInput()).valueAsNumber).toBe(30);
	});

	it('adopts a company default that arrives after the create form opened', async () => {
		// Settings not loaded yet: the page passes undefined
		const { rerender } = render(UserModalHarness, {
			props: { open: true, user: null, defaultVacationDays: undefined }
		});
		expect(await balanceInput()).toHaveValue(null);

		await rerender({ defaultVacationDays: 30 });

		await waitFor(async () => expect((await balanceInput()).valueAsNumber).toBe(30));
	});

	it('rejects an emptied balance while the company default is unknown', async () => {
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: null } });
		await user.type(await nameInput(), 'Bob');
		await user.type(screen.getByLabelText(/Email/), 'bob@example.com');
		await user.type(screen.getByLabelText(/^Password/), 'password123');

		// An emptied field is still a mistake
		await user.type(await balanceInput(), '1{Backspace}');
		await user.click(screen.getByRole('button', { name: 'Create User' }));
		expect(await screen.findByText('Enter a whole number between 0 and 365')).toBeInTheDocument();
		expect(admin.createUser).not.toHaveBeenCalled();
	});

	it('creates a user without a balance if the company default could not be loaded', async () => {
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: null } });
		await user.type(await nameInput(), 'Bob');
		await user.type(screen.getByLabelText(/Email/), 'bob@example.com');
		await user.type(screen.getByLabelText(/^Password/), 'password123');
		await user.click(screen.getByRole('button', { name: 'Create User' }));

		const [form] = vi.mocked(admin.createUser).mock.lastCall!;
		expect(form.name).toBe('Bob');
		expect(form.vacationBalance).toBeUndefined();
	});

	it('keeps a balance the admin typed when the company default arrives later', async () => {
		const user = userEvent.setup();
		const { rerender } = render(UserModalHarness, {
			props: { open: true, user: null, defaultVacationDays: undefined }
		});
		const balance = await balanceInput();
		await user.clear(balance);
		await user.type(balance, '12');

		await rerender({ defaultVacationDays: 30 });

		expect((await balanceInput()).valueAsNumber).toBe(12);
	});

	it('rejects an empty or out-of-range balance without calling the API', async () => {
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: alice } });

		const balance = await balanceInput();
		await user.clear(balance);
		await user.click(screen.getByRole('button', { name: 'Save Changes' }));

		expect(await screen.findByText('Enter a whole number between 0 and 365')).toBeInTheDocument();
		expect(admin.updateUser).not.toHaveBeenCalled();
	});

	// Sending the rest would take back what another admin has changed since the form was opened
	it('saves only what was changed, trimmed, and closes', async () => {
		const user = userEvent.setup();
		const onClosed = vi.fn();
		render(UserModal, { props: { open: true, user: alice, onClosed } });

		const input = await nameInput();
		await user.clear(input);
		await user.type(input, '  Alice Brown  ');
		await user.click(screen.getByRole('button', { name: 'Save Changes' }));

		expect(admin.updateUser).toHaveBeenCalledWith('u1', { name: 'Alice Brown' });
		await waitFor(() => expect(onClosed).toHaveBeenCalledTimes(1));
	});

	it('does not mistake an incomplete date for a removed one', async () => {
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: alice } });

		// Browsers report an empty value while a part of the date is missing; jsdom has no such state
		const date = await screen.findByLabelText<HTMLInputElement>('Start Date');
		await user.clear(date);
		Object.defineProperty(date, 'validity', { value: { badInput: true } });
		await user.click(screen.getByRole('button', { name: 'Save Changes' }));

		expect(await screen.findByText('Enter a complete date or clear the field')).toBeInTheDocument();
		expect(admin.updateUser).not.toHaveBeenCalled();
	});

	it('does not send a name with spaces around it that the admin left alone', async () => {
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: { ...alice, name: ' Alice ' } } });

		await user.clear(await screen.findByLabelText('Start Date'));
		await user.click(screen.getByRole('button', { name: 'Save Changes' }));

		expect(admin.updateUser).toHaveBeenCalledWith('u1', { startDate: '' });
	});

	it('can remove the start date', async () => {
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: alice } });

		await user.clear(await screen.findByLabelText('Start Date'));
		await user.click(screen.getByRole('button', { name: 'Save Changes' }));

		expect(admin.updateUser).toHaveBeenCalledWith('u1', { startDate: '' });
	});

	// An approval may have deducted days since the form was opened
	it('does not send a balance the admin left alone', async () => {
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: alice } });

		await user.type(await nameInput(), ' Jr');
		await user.type(await balanceInput(), '1{Backspace}');
		await user.click(screen.getByRole('button', { name: 'Save Changes' }));

		const [, changes] = vi.mocked(admin.updateUser).mock.lastCall!;
		expect(changes).not.toHaveProperty('vacationBalance');
		expect(changes).not.toHaveProperty('expectedBalance');
	});

	it('does not replace a balance that changed during the edit because of a double click', async () => {
		vi.mocked(admin.updateUser).mockRejectedValueOnce(
			new ApiException('BALANCE_CHANGED', 'changed to 17', 409, { current: 17 })
		);
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: alice } });
		await user.clear(await balanceInput());
		await user.type(await balanceInput(), '22');
		await user.dblClick(screen.getByRole('button', { name: 'Save Changes' }));
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

		const [first, ...repeated] = vi.mocked(admin.updateUser).mock.calls;
		expect(first[1]).toMatchObject({ vacationBalance: 22, expectedBalance: 20 });
		expect(repeated).toHaveLength(1);
		expect(repeated[0][1]).not.toHaveProperty('vacationBalance');
	});

	it('replaces a balance that changed during the edit only when it is entered again', async () => {
		vi.mocked(admin.updateUser).mockRejectedValueOnce(
			new ApiException('BALANCE_CHANGED', 'changed to 17', 409, { current: 17 })
		);
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: alice } });
		await user.clear(await balanceInput());
		await user.type(await balanceInput(), '22');
		const save = screen.getByRole('button', { name: 'Save Changes' });

		await user.click(save);
		expect(admin.updateUser).toHaveBeenLastCalledWith(
			'u1',
			expect.objectContaining({ vacationBalance: 22, expectedBalance: 20 })
		);
		expect(await screen.findByText('changed to 17')).toBeInTheDocument();
		expect(await balanceInput()).toHaveValue(17);

		await user.clear(await balanceInput());
		await user.type(await balanceInput(), '22');
		await user.click(save);
		expect(admin.updateUser).toHaveBeenLastCalledWith(
			'u1',
			expect.objectContaining({ vacationBalance: 22, expectedBalance: 17 })
		);
	});

	it('sends a balance the admin changed', async () => {
		const user = userEvent.setup();
		render(UserModal, { props: { open: true, user: alice } });

		await user.clear(await balanceInput());
		await user.type(await balanceInput(), '0');
		await user.click(screen.getByRole('button', { name: 'Save Changes' }));

		expect(admin.updateUser).toHaveBeenCalledWith(
			'u1',
			expect.objectContaining({ vacationBalance: 0, expectedBalance: 20 })
		);
	});
});
