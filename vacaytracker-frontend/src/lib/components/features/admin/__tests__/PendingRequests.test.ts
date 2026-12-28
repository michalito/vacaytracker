import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent } from '@testing-library/user-event';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { VacationRequest } from '#lib/types/index.js';

vi.mock('#lib/api/admin.js', () => ({
	adminApi: { pendingRequests: vi.fn(), reviewRequest: vi.fn() }
}));
vi.mock('#lib/api/calendar.js', () => ({
	calendarApi: { getMonth: vi.fn().mockResolvedValue({ vacations: [] }) }
}));

import { adminApi } from '#lib/api/admin.js';
import { ApiException } from '#lib/api/client.js';
import { admin } from '#lib/stores/admin.svelte.js';
import { toast } from '#lib/stores/toast.svelte.js';
import PendingRequests from '../PendingRequests.svelte';

function makeRequest(id: string, userName: string): VacationRequest {
	return {
		id,
		userId: `user-${id}`,
		userName,
		startDate: '2026-11-02',
		endDate: '2026-11-03',
		totalDays: 2,
		status: 'pending',
		createdAt: '2026-10-01T00:00:00Z',
		updatedAt: '2026-10-01T00:00:00Z'
	};
}

const alice = makeRequest('r1', 'Alice Smith');
const bob = makeRequest('r2', 'Bob Jones');

function servePending(...requests: VacationRequest[]) {
	vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests, total: requests.length });
}

/** Makes the next review succeed on the server */
function acceptReview(request: VacationRequest, status: 'approved' | 'rejected') {
	vi.mocked(adminApi.reviewRequest).mockImplementationOnce(async () => {
		servePending(...[alice, bob].filter((r) => r.id !== request.id));
		return { ...request, status };
	});
}

function reasonField() {
	return screen.findByLabelText<HTMLTextAreaElement>('Reason (optional)');
}

describe('PendingRequests', () => {
	beforeEach(async () => {
		toast.dismissAll();
		servePending(alice, bob);
		await admin.fetchPendingRequests({ force: true });
	});

	// Vacation can be requested until the end of the next vacation year
	it('says in which year a vacation is, also in the dialogs', async () => {
		const user = userEvent.setup();
		const { container } = render(PendingRequests);
		expect(container).toHaveTextContent('2 Nov 2026 - 3 Nov 2026');

		for (const name of ['Approve', 'Reject']) {
			await user.click(screen.getAllByRole('button', { name })[0]);
			const dialog = await screen.findByRole('dialog', { name: `${name} Request` });
			expect(dialog).toHaveTextContent('2 Nov 2026 – 3 Nov 2026');
			await user.click(screen.getByRole('button', { name: 'Cancel' }));
			await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
		}
	});

	it("does not carry one rejection reason into the next employee's rejection", async () => {
		acceptReview(alice, 'rejected');
		const user = userEvent.setup();
		render(PendingRequests);

		await user.click(screen.getAllByRole('button', { name: 'Reject' })[0]);
		await user.type(await reasonField(), 'Team offsite');
		await user.click(screen.getByRole('button', { name: 'Reject Request' }));

		expect(adminApi.reviewRequest).toHaveBeenCalledWith('r1', 'rejected', 'Team offsite');
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

		// Only Bob's request is left
		await user.click(screen.getByRole('button', { name: 'Reject' }));
		expect((await reasonField()).value).toBe('');
	});

	it('clears a typed reason when the dialog is cancelled and reopened', async () => {
		const user = userEvent.setup();
		render(PendingRequests);

		await user.click(screen.getAllByRole('button', { name: 'Reject' })[0]);
		await user.type(await reasonField(), 'Draft');
		await user.click(screen.getByRole('button', { name: 'Cancel' }));
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

		await user.click(screen.getAllByRole('button', { name: 'Reject' })[0]);
		expect((await reasonField()).value).toBe('');
	});

	it('sends no reason when only whitespace was typed', async () => {
		acceptReview(alice, 'rejected');
		const user = userEvent.setup();
		render(PendingRequests);

		await user.click(screen.getAllByRole('button', { name: 'Reject' })[0]);
		await user.type(await reasonField(), '   ');
		await user.click(screen.getByRole('button', { name: 'Reject Request' }));

		expect(adminApi.reviewRequest).toHaveBeenCalledWith('r1', 'rejected', undefined);
	});

	it('approves the selected request, closes the dialog and removes it from the list', async () => {
		acceptReview(bob, 'approved');
		const user = userEvent.setup();
		render(PendingRequests);

		await user.click(screen.getAllByRole('button', { name: 'Approve' })[1]);
		expect(await screen.findByRole('dialog', { name: 'Approve Request' })).toHaveTextContent(
			'Bob Jones'
		);
		await user.click(screen.getByRole('button', { name: 'Approve Request' }));

		expect(adminApi.reviewRequest).toHaveBeenCalledWith('r2', 'approved', undefined);
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
		expect(screen.getByText('Alice Smith')).toBeInTheDocument();
		expect(screen.queryByText('Bob Jones')).not.toBeInTheDocument();
	});

	it.each([
		['Approve', 'Approve Request'],
		['Reject', 'Reject Request']
	])('keeps the "%s" dialog open until the server has answered', async (button, name) => {
		const answer = Promise.withResolvers<VacationRequest>();
		vi.mocked(adminApi.reviewRequest).mockReturnValueOnce(answer.promise);
		const user = userEvent.setup();
		render(PendingRequests);
		await user.click(screen.getAllByRole('button', { name: button })[0]);
		await user.click(await screen.findByRole('button', { name }));

		await user.keyboard('{Escape}');

		expect(screen.getByRole('dialog', { name })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Cancel' })).toBeDisabled();
		expect(screen.getByRole('button', { name: /^Close/ })).toBeDisabled();

		servePending(bob);
		answer.resolve(alice);
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
	});

	async function approveAlice() {
		const user = userEvent.setup();
		render(PendingRequests);
		await user.click(screen.getAllByRole('button', { name: 'Approve' })[0]);
		await user.click(await screen.findByRole('button', { name: 'Approve Request' }));
		await waitFor(() => expect(toast.toasts).toHaveLength(1));
	}

	it('says why an approval was refused and keeps the dialog open for another try', async () => {
		vi.mocked(adminApi.reviewRequest).mockRejectedValueOnce(
			new ApiException('INSUFFICIENT_BALANCE', 'Only 1 day left', 422)
		);

		await approveAlice();

		expect(toast.toasts[0]).toMatchObject({
			type: 'error',
			title: 'Failed to approve request',
			description: 'Only 1 day left'
		});
		expect(screen.getByRole('dialog', { name: 'Approve Request' })).toBeInTheDocument();
	});

	it('closes the dialog when the request was cancelled in the meantime', async () => {
		vi.mocked(adminApi.reviewRequest).mockImplementationOnce(async () => {
			servePending(bob);
			throw new ApiException('REQUEST_NOT_FOUND', 'Request not found', 404);
		});

		await approveAlice();

		expect(toast.toasts[0]).toMatchObject({ type: 'error', description: 'Request not found' });
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
		expect(screen.queryByText('Alice Smith')).not.toBeInTheDocument();
	});
});
