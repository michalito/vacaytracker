import { render, screen, waitFor, within } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { VacationRequest } from '#lib/types/index.js';

vi.mock('#lib/stores/vacation.svelte.js', () => ({
	vacation: { cancelRequest: vi.fn() }
}));

import { toast } from '#lib/stores/toast.svelte.js';
import { vacation } from '#lib/stores/vacation.svelte.js';
import RequestTabs from '../RequestTabs.svelte';

function makeRequest(overrides: Partial<VacationRequest>): VacationRequest {
	return {
		id: 'r1',
		userId: 'u1',
		startDate: '2026-06-15',
		endDate: '2026-06-17',
		totalDays: 3,
		status: 'pending',
		createdAt: '2026-01-01T00:00:00Z',
		updatedAt: '2026-01-01T00:00:00Z',
		...overrides
	};
}

const none = { pendingRequests: [], upcomingRequests: [], pastRequests: [] };

describe('RequestTabs', () => {
	beforeEach(() => {
		toast.dismissAll();
		vi.mocked(vacation.cancelRequest).mockReset().mockResolvedValue(undefined);
		vi.useFakeTimers({ toFake: ['Date'] });
		vi.setSystemTime(new Date(2026, 5, 10, 12)); // Noon on June 10, 2026
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	describe('cancelling a pending request', () => {
		async function openDialog() {
			const user = userEvent.setup();
			const { rerender } = render(RequestTabs, {
				props: { ...none, pendingRequests: [makeRequest({})] }
			});
			await user.click(screen.getByRole('button', { name: 'Cancel Request' }));
			const dialog = await screen.findByRole('alertdialog', { name: 'Cancel Request' });
			expect(dialog).toHaveTextContent('15 Jun 2026 - 17 Jun 2026');
			return { user, rerender };
		}

		function confirm() {
			const dialog = within(screen.getByRole('alertdialog'));
			return dialog.getByRole('button', { name: 'Cancel Request' });
		}

		it('asks first', async () => {
			const { user } = await openDialog();

			await user.click(screen.getByRole('button', { name: 'Keep Request' }));

			await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
			expect(vacation.cancelRequest).not.toHaveBeenCalled();
		});

		it('cancels the request and closes', async () => {
			const { user, rerender } = await openDialog();
			vi.mocked(vacation.cancelRequest).mockImplementation(() => rerender(none));

			await user.click(confirm());

			expect(vacation.cancelRequest).toHaveBeenCalledWith('r1');
			await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
			expect(toast.toasts[0].title).toBe('Request cancelled');
		});

		it('closes with the reason when the request was approved in the meantime', async () => {
			const { user, rerender } = await openDialog();
			vi.mocked(vacation.cancelRequest).mockImplementation(async () => {
				await rerender({ ...none, upcomingRequests: [makeRequest({ status: 'approved' })] });
				throw new Error('Cannot cancel an approved request');
			});

			await user.click(confirm());

			await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
			expect(toast.toasts[0]).toMatchObject({
				title: 'Failed to cancel request',
				description: 'Cannot cancel an approved request'
			});
		});

		it('stays open for another try when the server cannot be reached', async () => {
			const { user } = await openDialog();
			vi.mocked(vacation.cancelRequest).mockRejectedValue(new Error('Failed to fetch'));

			await user.click(confirm());

			await waitFor(() => expect(toast.toasts).toHaveLength(1));
			expect(screen.getByRole('alertdialog')).toBeInTheDocument();
		});
	});

	it('shows as many requests as it counts, so that each can be cancelled', () => {
		const pendingRequests = Array.from({ length: 51 }, (_, i) => makeRequest({ id: `r${i}` }));

		render(RequestTabs, { props: { ...none, pendingRequests } });

		expect(screen.getByRole('tab', { name: 'Pending 51' })).toBeInTheDocument();
		expect(screen.getAllByRole('button', { name: 'Cancel Request' })).toHaveLength(51);
	});

	it.each([
		['2026-06-08', 'Happening now'],
		['2026-06-10', 'Starts today'],
		['2026-06-11', 'Starts tomorrow'],
		['2026-06-15', 'in 5 days']
	])('labels an approved vacation from %s "%s"', (startDate, label) => {
		const request = makeRequest({ startDate, status: 'approved' });
		render(RequestTabs, { props: { ...none, upcomingRequests: [request] } });

		expect(screen.getByText(label)).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Cancel Request' })).not.toBeInTheDocument();
	});
});
