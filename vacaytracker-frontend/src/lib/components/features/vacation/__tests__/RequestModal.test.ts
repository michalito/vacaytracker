import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';

vi.mock('#lib/stores/vacation.svelte.js', async () => {
	// Reactive like the real store, which can reload the balances while the form is open
	const { SvelteMap } = await import('svelte/reactivity');
	const state = new SvelteMap<string, Balance[]>();
	return {
		vacation: {
			createRequest: vi.fn(),
			get balances() {
				return state.get('balances') ?? [];
			},
			set balances(balances: Balance[]) {
				state.set('balances', balances);
			}
		}
	};
});

import { mockBalance } from '#lib/__mocks__/balance.js';
import { vacation } from '#lib/stores/vacation.svelte.js';
import type { Balance, VacationRequest } from '#lib/types/index.js';
import RequestModal from '../RequestModal.svelte';

/** The balances of this vacation year and the next */
function serve(...balances: Balance[]) {
	Object.assign(vacation, { balances });
}

function reasonField() {
	return screen.findByLabelText<HTMLTextAreaElement>('Reason (optional)');
}

describe('RequestModal', () => {
	beforeEach(() => {
		vi.mocked(vacation.createRequest).mockReset();
		serve(mockBalance({ total: 10 }), mockBalance({ from: '2027-01-01', to: '2027-12-31' }));
	});

	it('starts with an empty form when reopened after Cancel', async () => {
		const user = userEvent.setup();
		const { rerender } = render(RequestModal, { props: { open: true } });

		await user.type(await reasonField(), 'Old reason');
		await user.click(screen.getByRole('button', { name: 'Cancel' }));
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

		await rerender({ open: false });
		await rerender({ open: true });
		expect((await reasonField()).value).toBe('');
	});

	it('requires a date range before submitting', async () => {
		const user = userEvent.setup();
		render(RequestModal, { props: { open: true } });

		await user.click(await screen.findByRole('button', { name: 'Submit Request' }));

		expect(await screen.findByRole('alert')).toHaveTextContent('Please select a date range');
	});

	it('labels its icon-only buttons', async () => {
		render(RequestModal, { props: { open: true } });

		expect(await screen.findByRole('dialog', { name: 'Request Vacation' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Close request form' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Open calendar' })).toBeInTheDocument();
	});

	// Bits must render exactly the months it navigates; a CSS-hidden month would stay reachable
	// by keyboard on small screens
	it.each([
		[false, 1],
		[true, 2]
	])('wide screen = %s renders %i month grid(s)', async (wide, grids) => {
		vi.spyOn(window, 'matchMedia').mockImplementation(
			(query: string) =>
				({
					matches: wide,
					media: query,
					addEventListener: () => {},
					removeEventListener: () => {}
				}) as unknown as MediaQueryList
		);
		const user = userEvent.setup();
		render(RequestModal, { props: { open: true } });

		await user.click(await screen.findByRole('button', { name: 'Open calendar' }));

		await waitFor(() =>
			expect(document.querySelectorAll('[data-popover-content] table')).toHaveLength(grids)
		);
	});

	describe('with a date range', () => {
		beforeEach(() => {
			// Fake only Date so user-event timers keep working; Monday 1 June 2026
			vi.useFakeTimers({ toFake: ['Date'] });
			vi.setSystemTime(new Date(2026, 5, 1, 9, 0));
		});

		afterEach(() => {
			vi.useRealTimers();
		});

		/** Picks a range that starts this month and ends in this month or the next */
		async function pickRange(start: string, end: string, { nextMonth = false } = {}) {
			const user = userEvent.setup();
			await user.click(await screen.findByRole('button', { name: 'Open calendar' }));
			for (const value of [start, end]) {
				if (nextMonth && value === end) {
					await user.click(screen.getByLabelText('Next month'));
				}
				const day = await waitFor(() => {
					const el = document.querySelector<HTMLElement>(
						`.calendar-day[data-value="${value}"]:not([data-outside-month])`
					);
					if (!el) throw new Error(`day ${value} not rendered`);
					return el;
				});
				await user.click(day);
			}
		}

		/** The rows of the summary, with the vacation years above them */
		function summary() {
			const [first] = screen.getAllByText(/^(Available|Days Requested):$/);
			const rows = [...first.parentElement!.parentElement!.children];
			return rows.map((row) => row.textContent.replace(/\s+/g, ' ').trim());
		}

		const requestedDays = () => summary().find((row) => row.startsWith('Days Requested:'));

		it('keeps the dates while the request is sent', async () => {
			const answer = Promise.withResolvers<VacationRequest>();
			vi.mocked(vacation.createRequest).mockReturnValue(answer.promise);
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-08', '2026-06-12');
			const [startDay] = document.querySelectorAll<HTMLElement>('[data-segment="day"]');
			await fireEvent.keyDown(startDay, { key: 'ArrowUp' });
			expect(startDay).toHaveTextContent('09');

			// Unlike browsers, user-event sends no keys to anything in a disabled fieldset
			await user.click(screen.getByRole('button', { name: 'Submit Request' }));
			await fireEvent.keyDown(startDay, { key: 'ArrowUp' });
			expect(startDay).toHaveTextContent('09');
			expect(vacation.createRequest).toHaveBeenCalledExactlyOnceWith({
				startDate: '09/06/2026',
				endDate: '12/06/2026',
				reason: undefined
			});

			answer.resolve({ status: 'pending' } as VacationRequest);
			await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
		});

		it('shows what is available, and what would remain', async () => {
			const nextYear = mockBalance({ from: '2027-01-01', to: '2027-12-31' });
			serve(mockBalance({ total: 25, used: 5, upcoming: 3, pending: 2 }), nextYear);
			render(RequestModal, { props: { open: true } });
			await screen.findByRole('dialog');
			expect(summary()).toEqual(['1 Jan 2026 – 31 Dec 2026', 'Available: 15 days']);

			await pickRange('2026-06-08', '2026-06-12');

			await waitFor(() =>
				expect(summary()).toEqual([
					'1 Jan 2026 – 31 Dec 2026',
					'Available: 15 days',
					'Days Requested: 5 days',
					'Remaining After: 10 days',
					'* Non-working days are excluded per company policy'
				])
			);
		});

		it('does not send a request for more days than are available', async () => {
			serve(mockBalance({ total: 10, pending: 6 }));
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-08', '2026-06-12');

			await user.click(screen.getByRole('button', { name: 'Submit Request' }));

			expect(await screen.findByRole('alert')).toHaveTextContent(
				'Not enough vacation days until 31 Dec 2026: 5 requested, 4 available'
			);
			expect(vacation.createRequest).not.toHaveBeenCalled();
		});

		it('takes the error back when there are enough days by now', async () => {
			serve(mockBalance({ total: 4 }));
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-08', '2026-06-12');
			await user.click(screen.getByRole('button', { name: 'Submit Request' }));
			expect(await screen.findByRole('alert')).toHaveTextContent('5 requested, 4 available');

			serve(mockBalance({ total: 7 }));

			await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
		});

		// For example when the balance is reloaded after the request was created
		it('does not complain about a problem that comes up after submitting', async () => {
			serve(mockBalance({ total: 5 }));
			vi.mocked(vacation.createRequest).mockRejectedValue(new Error('offline'));
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-08', '2026-06-12');
			await user.click(screen.getByRole('button', { name: 'Submit Request' }));
			expect(vacation.createRequest).toHaveBeenCalledOnce();

			serve(mockBalance({ total: 5, pending: 5 }));

			await waitFor(() => expect(summary()).toContain('Available: 0 days'));
			expect(screen.queryByRole('alert')).not.toBeInTheDocument();
		});

		it('says when more days are taken than there are', async () => {
			serve(mockBalance({ total: 3, used: 5 }));
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-08', '2026-06-12');

			await user.click(screen.getByRole('button', { name: 'Submit Request' }));

			expect(await screen.findByRole('alert')).toHaveTextContent('5 requested, -2 available');
		});

		// Tuesday 30 June is the last day of a vacation year that starts in July
		it('takes the days of a vacation from the vacation years they are in', async () => {
			const thisYear = { from: '2025-07-01', to: '2026-06-30' };
			const nextYear = { from: '2026-07-01', to: '2027-06-30' };
			serve(mockBalance({ ...thisYear, total: 2 }), mockBalance({ ...nextYear, total: 2 }));
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });

			await pickRange('2026-06-29', '2026-07-03', { nextMonth: true });

			await waitFor(() =>
				expect(summary()).toEqual([
					'1 Jul 2025 – 30 Jun 2026',
					'Available: 2 days',
					'Days Requested: 2 days',
					'Remaining After: 0 days',
					'1 Jul 2026 – 30 Jun 2027',
					'Available: 2 days',
					'Days Requested: 3 days',
					'Remaining After: -1 days',
					'* Non-working days are excluded per company policy'
				])
			);
			await user.click(screen.getByRole('button', { name: 'Submit Request' }));
			expect(await screen.findByRole('alert')).toHaveTextContent(
				'days until 30 Jun 2027: 3 requested, 2 available'
			);
			expect(vacation.createRequest).not.toHaveBeenCalled();
		});

		// For example because the yearly days were lowered after a vacation was approved
		it('does not mind a negative balance in a year without days of the vacation', async () => {
			serve(
				mockBalance({ total: 5 }),
				mockBalance({ from: '2027-01-01', to: '2027-12-31', total: 0, upcoming: 1 })
			);
			vi.mocked(vacation.createRequest).mockResolvedValue({ status: 'pending' } as VacationRequest);
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-08', '2026-06-12');

			await user.click(screen.getByRole('button', { name: 'Submit Request' }));

			expect(vacation.createRequest).toHaveBeenCalledOnce();
		});

		it('only offers the days until the end of the next vacation year', async () => {
			serve(mockBalance({ to: '2026-06-10' }));
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });

			await user.click(await screen.findByRole('button', { name: 'Open calendar' }));

			const day = (date: string) => document.querySelector(`.calendar-day[data-value="${date}"]`);
			await waitFor(() => expect(day('2026-06-10')).not.toHaveAttribute('data-disabled'));
			expect(day('2026-06-11')).toHaveAttribute('data-disabled');
		});

		it('does not take a day that has ended since the form was opened', async () => {
			vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
			vi.setSystemTime(new Date(2026, 5, 1, 23, 58));
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-01', '2026-06-02');

			vi.advanceTimersByTime(5 * 60 * 1000);
			await user.click(screen.getByRole('button', { name: 'Submit Request' }));

			expect(await screen.findByRole('alert')).toHaveTextContent('cannot be in the past');
			expect(vacation.createRequest).not.toHaveBeenCalled();
			await user.click(screen.getByRole('button', { name: 'Open calendar' }));
			const day = (date: string) => document.querySelector(`.calendar-day[data-value="${date}"]`);
			await waitFor(() => expect(day('2026-06-02')).not.toHaveAttribute('data-disabled'));
			expect(day('2026-06-01')).toHaveAttribute('data-disabled');
		});

		it('follows the server into a new vacation year that begins later here', async () => {
			vi.setSystemTime(new Date(2026, 5, 30, 22));
			const thisYear = mockBalance({ from: '2025-07-01', to: '2026-06-30' });
			const nextYear = mockBalance({ from: '2026-07-01', to: '2027-06-30' });
			serve(thisYear, nextYear);
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-30', '2026-07-01', { nextMonth: true });

			serve(nextYear);
			await user.click(screen.getByRole('button', { name: 'Submit Request' }));

			expect(await screen.findByRole('alert')).toHaveTextContent('cannot be in the past');
			expect(vacation.createRequest).not.toHaveBeenCalled();
			await user.click(screen.getByRole('button', { name: 'Open calendar' }));
			const lastOfJune = await screen.findByLabelText('Tuesday, 30 June 2026');
			expect(lastOfJune).not.toHaveAttribute('data-outside-month');
			expect(lastOfJune).toHaveAttribute('data-disabled');
		});

		it('leaves the check to the server if the balances could not be loaded', async () => {
			serve();
			vi.mocked(vacation.createRequest).mockResolvedValue({ status: 'pending' } as VacationRequest);
			const user = userEvent.setup();
			render(RequestModal, { props: { open: true } });
			await pickRange('2026-06-08', '2026-06-12');
			expect(requestedDays()).toBe('Days Requested: 5 days');

			await user.click(screen.getByRole('button', { name: 'Submit Request' }));

			expect(vacation.createRequest).toHaveBeenCalledOnce();
		});

		it('counts days with the company policy instead of a hard-coded weekend', async () => {
			// Only Fridays are non-working for this company
			render(RequestModal, {
				props: { open: true, weekendPolicy: { excludeWeekends: true, excludedDays: [5] } }
			});

			await pickRange('2026-06-08', '2026-06-14'); // Mon .. Sun

			await waitFor(() => expect(requestedDays()).toBe('Days Requested: 6 days'));
		});

		it('counts every day when the policy is off', async () => {
			render(RequestModal, {
				props: { open: true, weekendPolicy: { excludeWeekends: false, excludedDays: [0, 6] } }
			});

			await pickRange('2026-06-08', '2026-06-14');

			await waitFor(() => expect(requestedDays()).toBe('Days Requested: 7 days'));
		});
	});
});
