import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent, type UserEvent } from '@testing-library/user-event';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mockBalance, mockYear } from '#lib/__mocks__/balance.js';
import type { ManagedUser } from '#lib/types/index.js';

vi.mock('#lib/stores/admin.svelte.js', () => ({
	admin: { createUser: vi.fn(), updateUser: vi.fn() }
}));

import { admin } from '#lib/stores/admin.svelte.js';
import UserModal from '../UserModal.svelte';
import UserModalHarness from './UserModalHarness.svelte';

const alice: ManagedUser = {
	id: 'u1',
	email: 'alice@example.com',
	name: 'Alice Smith',
	role: 'employee',
	yearlyDays: 20,
	balance: mockBalance({ total: 20 }),
	startDate: '2024-03-01',
	emailPreferences: { vacationUpdates: true, weeklyDigest: false, teamNotifications: true },
	createdAt: '2024-03-01T00:00:00Z',
	updatedAt: '2024-03-01T00:00:00Z'
};

function nameInput() {
	return screen.findByPlaceholderText<HTMLInputElement>('John Doe');
}

function yearlyInput() {
	return screen.findByLabelText<HTMLInputElement>('Vacation Days per Year');
}

function leftInput() {
	return screen.findByLabelText<HTMLInputElement>('Days Left until 31 Dec 2026');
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

	it('opens an empty create form after an edit', async () => {
		const user = userEvent.setup();
		const { rerender } = render(UserModalHarness, { props: { open: true, user: alice } });
		expect(await yearlyInput()).toHaveValue(20);
		await user.click(screen.getByRole('button', { name: 'Cancel' }));
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

		await rerender({ open: false });
		await rerender({ user: null, vacationYear: mockYear, open: true });

		expect(await screen.findByRole('dialog', { name: 'Create User' })).toBeInTheDocument();
		expect((await nameInput()).value).toBe('');
		expect(await yearlyInput()).toHaveValue(null);
		expect(await leftInput()).toHaveValue(null);
	});

	it('says what an empty number of days means, once that is known', async () => {
		const { rerender } = render(UserModalHarness, {
			props: { open: true, user: null, defaultVacationDays: undefined }
		});
		expect(await yearlyInput()).toHaveAttribute('placeholder', 'Company default');

		await rerender({ defaultVacationDays: 30 });

		await waitFor(async () =>
			expect(await yearlyInput()).toHaveAttribute('placeholder', 'Company default (30)')
		);
		expect(await yearlyInput()).toHaveValue(null);
	});

	describe('creating a user', () => {
		async function fillIn(user: UserEvent, yearlyDays: string, daysLeft: string) {
			const modal = render(UserModalHarness, {
				props: { open: true, user: null, vacationYear: mockYear }
			});
			await user.type(await nameInput(), 'Bob');
			await user.type(screen.getByLabelText(/Email/), 'bob@example.com');
			await user.type(screen.getByLabelText(/^Password/), 'password123');
			if (yearlyDays) await user.type(await yearlyInput(), yearlyDays);
			if (daysLeft) await user.type(await leftInput(), daysLeft);
			await user.click(screen.getByRole('button', { name: 'Create User' }));
			return modal;
		}

		it.each([
			['', '', undefined, undefined],
			['30', '', 30, undefined],
			['', '12', undefined, 12],
			['30', '0', 30, 0]
		])('sends the days that were entered (%o, %o)', async (yearly, left, yearlyDays, daysLeft) => {
			await fillIn(userEvent.setup(), yearly, left);

			expect(admin.createUser).toHaveBeenCalledExactlyOnceWith({
				name: 'Bob',
				email: 'bob@example.com',
				password: 'password123',
				role: 'employee',
				yearlyDays,
				daysLeft,
				expectedFrom: left ? '2026-01-01' : undefined,
				startDate: undefined
			});
		});

		it('asks again how many days are left when a new vacation year has begun', async () => {
			const user = userEvent.setup();
			vi.mocked(admin.createUser).mockRejectedValueOnce(new Error('another year'));
			const { rerender } = await fillIn(user, '', '1');
			const submit = () => user.click(screen.getByRole('button', { name: 'Create User' }));

			await rerender({ vacationYear: { from: '2027-01-01', to: '2027-12-31' } });
			await submit();

			const input = await screen.findByLabelText('Days Left until 31 Dec 2027');
			expect(input).toHaveAccessibleDescription(
				'The vacation year has changed. Enter the days left until 31 Dec 2027'
			);
			expect(admin.createUser).toHaveBeenCalledOnce();

			await user.type(input, '{Backspace}1'); // the same number, but on purpose
			await submit();
			expect(admin.createUser).toHaveBeenLastCalledWith(
				expect.objectContaining({ daysLeft: 1, expectedFrom: '2027-01-01' })
			);
		});

		it('does not ask for the days left while the vacation year is not known', async () => {
			render(UserModal, { props: { open: true, user: null } });

			expect(await yearlyInput()).toBeInTheDocument();
			expect(screen.queryByLabelText(/Days Left/)).not.toBeInTheDocument();
		});

		it.each([
			['366', '', yearlyInput],
			['1.5', '', yearlyInput],
			['', '-1', leftInput]
		])('refuses %o and %o', async (yearly, left, field) => {
			await fillIn(userEvent.setup(), yearly, left);

			expect(await field()).toHaveAccessibleDescription('Enter a whole number between 0 and 365');
			expect(admin.createUser).not.toHaveBeenCalled();
		});
	});

	describe('editing the days per year', () => {
		it('sends a new number', async () => {
			const user = userEvent.setup();
			render(UserModal, { props: { open: true, user: alice } });
			expect(screen.queryByLabelText('Days Left This Year')).not.toBeInTheDocument();

			await user.clear(await yearlyInput());
			await user.type(await yearlyInput(), '0');
			await user.click(screen.getByRole('button', { name: 'Save Changes' }));

			expect(admin.updateUser).toHaveBeenCalledWith('u1', { yearlyDays: 0 });
		});

		it('returns to the company default when the field is emptied', async () => {
			const user = userEvent.setup();
			render(UserModal, { props: { open: true, user: alice } });

			await user.clear(await yearlyInput());
			await user.click(screen.getByRole('button', { name: 'Save Changes' }));

			expect(admin.updateUser).toHaveBeenCalledWith('u1', { yearlyDays: null });
		});

		it('does not send a default that the admin left alone', async () => {
			const user = userEvent.setup();
			render(UserModal, { props: { open: true, user: { ...alice, yearlyDays: null } } });

			await user.type(await nameInput(), ' Jr');
			await user.type(await yearlyInput(), '1{Backspace}');
			await user.click(screen.getByRole('button', { name: 'Save Changes' }));

			expect(admin.updateUser).toHaveBeenCalledWith('u1', { name: 'Alice Smith Jr' });
		});

		it('does not mistake something unreadable for the default', async () => {
			const user = userEvent.setup();
			render(UserModal, { props: { open: true, user: alice } });

			// Browsers report an empty value for "1e"; jsdom does not take the letter
			const days = await yearlyInput();
			await user.clear(days);
			Object.defineProperty(days, 'validity', { value: { badInput: true } });
			await user.click(screen.getByRole('button', { name: 'Save Changes' }));

			expect(days).toHaveAccessibleDescription('Enter a whole number between 0 and 365');
			expect(admin.updateUser).not.toHaveBeenCalled();
		});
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
});
