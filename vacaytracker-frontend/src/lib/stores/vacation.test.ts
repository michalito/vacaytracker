import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import type { User, VacationRequest } from '#lib/types/index.js';

vi.mock('#lib/api/vacation.js', () => ({
	vacationApi: { list: vi.fn(), create: vi.fn(), cancel: vi.fn() }
}));
vi.mock('#lib/api/admin.js', () => ({
	adminApi: { pendingRequests: vi.fn() }
}));
vi.mock('#lib/api/auth.js', () => ({
	authApi: { login: vi.fn(), me: vi.fn() }
}));
vi.mock('#lib/api/calendar.js', () => ({
	calendarApi: { getMonth: vi.fn() }
}));

const DATES = { startDate: '01/07/2025', endDate: '05/07/2025' };

function mockRequest(overrides: Partial<VacationRequest> = {}): VacationRequest {
	return {
		id: '1',
		userId: 'user-1',
		startDate: '2025-06-23',
		endDate: '2025-06-27',
		totalDays: 5,
		status: 'pending',
		createdAt: '2025-05-01T00:00:00Z',
		updatedAt: '2025-05-01T00:00:00Z',
		...overrides
	};
}

function approved(id: string, startDate: string, endDate: string, totalDays: number) {
	return mockRequest({ id, startDate, endDate, totalDays, status: 'approved' });
}

function mockUser(vacationBalance: number): User {
	return {
		id: 'user-1',
		email: 'user@test.com',
		name: 'Test User',
		role: 'employee',
		vacationBalance,
		emailPreferences: { vacationUpdates: true, weeklyDigest: true, teamNotifications: true }
	};
}

function ids(requests: VacationRequest[]): string[] {
	return requests.map((r) => r.id);
}

/** Lets fetches that were started in the background finish */
async function settle(): Promise<void> {
	await vi.advanceTimersByTimeAsync(0);
}

describe('vacation store', () => {
	let vacation: (typeof import('#lib/stores/vacation.svelte.js'))['vacation'];
	let admin: (typeof import('#lib/stores/admin.svelte.js'))['admin'];
	let auth: (typeof import('#lib/stores/auth.svelte.js'))['auth'];
	let vacationApi: (typeof import('#lib/api/vacation.js'))['vacationApi'];
	let adminApi: (typeof import('#lib/api/admin.js'))['adminApi'];
	let authApi: (typeof import('#lib/api/auth.js'))['authApi'];
	let calendarApi: (typeof import('#lib/api/calendar.js'))['calendarApi'];
	let ApiException: (typeof import('#lib/api/client.js'))['ApiException'];

	/** What the server answers from now on */
	function serve(requests: VacationRequest[], balance = 20): void {
		vi.mocked(vacationApi.list).mockResolvedValue({ requests, total: requests.length });
		vi.mocked(authApi.me).mockResolvedValue(mockUser(balance));
	}

	beforeEach(async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date(2025, 5, 15, 12)); // Noon on June 15, 2025
		vi.resetModules();
		vi.clearAllMocks();

		({ vacation } = await import('#lib/stores/vacation.svelte.js'));
		({ admin } = await import('#lib/stores/admin.svelte.js'));
		({ auth } = await import('#lib/stores/auth.svelte.js'));
		({ vacationApi } = await import('#lib/api/vacation.js'));
		({ adminApi } = await import('#lib/api/admin.js'));
		({ authApi } = await import('#lib/api/auth.js'));
		({ calendarApi } = await import('#lib/api/calendar.js'));
		({ ApiException } = await import('#lib/api/client.js'));

		vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [], month: 6, year: 2025 });
		vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user: mockUser(20) });
		await auth.login('user@test.com', 'password');
		serve([]);
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	describe('fetchRequests', () => {
		it('loads the requests together with the balance', async () => {
			serve([mockRequest()], 12);

			await vacation.fetchRequests();

			expect(vacation.requests).toEqual([mockRequest()]);
			expect(auth.user?.vacationBalance).toBe(12);
		});

		it('only reports loading until there is something to show', async () => {
			const first = vacation.fetchRequests();
			expect(vacation.isLoading).toBe(true);
			await first;
			expect(vacation.isLoading).toBe(false);

			const second = vacation.fetchRequests({ force: true });
			expect(vacation.isLoading).toBe(false);
			await second;
		});

		it('keeps the requests it has when a refresh fails', async () => {
			serve([mockRequest()]);
			await vacation.fetchRequests();
			vi.mocked(vacationApi.list).mockRejectedValue(new Error('Network failure'));

			await vacation.fetchRequests({ force: true });

			expect(vacation.error).toBe('Network failure');
			expect(vacation.isLoading).toBe(false);
			expect(ids(vacation.requests)).toEqual(['1']);
		});

		it('uses the balance when only the requests cannot be loaded', async () => {
			serve([], 12);
			vi.mocked(vacationApi.list).mockRejectedValue(new Error('Requests are down'));

			await vacation.fetchRequests();

			expect(auth.user?.vacationBalance).toBe(12);
			expect(vacation.error).toBe('Requests are down');
			expect(vacation.hasLoaded).toBe(false);
		});

		it('uses the requests when only the balance cannot be loaded', async () => {
			serve([mockRequest()]);
			vi.mocked(authApi.me).mockRejectedValue(new Error('Balance is down'));

			await vacation.fetchRequests();

			expect(ids(vacation.requests)).toEqual(['1']);
			expect(vacation.error).toBe('Balance is down');
			expect(vacation.hasLoaded).toBe(true);
		});

		it('does not call data fresh after a failed refresh', async () => {
			serve([mockRequest()], 20);
			await vacation.fetchRequests();
			vi.mocked(authApi.me).mockRejectedValueOnce(new Error('Network failure'));
			await vacation.fetchRequests({ force: true });

			serve([mockRequest({ status: 'approved' })], 15);
			await vacation.fetchRequests();

			expect(auth.user?.vacationBalance).toBe(15);
			expect(vacation.error).toBeNull();
		});

		it('is answered from the cache for 5 minutes unless forced', async () => {
			await vacation.fetchRequests();
			await vacation.fetchRequests();
			expect(vacationApi.list).toHaveBeenCalledTimes(1);

			await vacation.fetchRequests({ force: true });
			expect(vacationApi.list).toHaveBeenCalledTimes(2);

			vi.advanceTimersByTime(5 * 60 * 1000 + 1);
			await vacation.fetchRequests();
			expect(vacationApi.list).toHaveBeenCalledTimes(3);
		});

		it('ignores an older answer that arrives after a newer one', async () => {
			let answerOld!: (value: { requests: VacationRequest[]; total: number }) => void;
			vi.mocked(vacationApi.list).mockReturnValueOnce(new Promise((r) => (answerOld = r)));
			vi.mocked(authApi.me).mockResolvedValueOnce(mockUser(20));
			const old = vacation.fetchRequests();

			serve([mockRequest({ status: 'approved' })], 15);
			await vacation.fetchRequests({ force: true });
			answerOld({ requests: [mockRequest()], total: 1 });
			await old;

			expect(vacation.requests[0].status).toBe('approved');
			expect(auth.user?.vacationBalance).toBe(15);
			expect(vacation.isLoading).toBe(false);
		});
	});

	describe('derived values', () => {
		it('sorts requests into pending, upcoming and past', async () => {
			serve([
				mockRequest({ id: 'pending' }),
				approved('later', '2025-08-04', '2025-08-08', 5),
				approved('sooner', '2025-07-07', '2025-07-11', 5),
				approved('ongoing', '2025-06-09', '2025-06-20', 10),
				approved('ends-today', '2025-06-13', '2025-06-15', 1),
				approved('over', '2025-03-03', '2025-03-07', 5),
				mockRequest({ id: 'rejected', status: 'rejected', createdAt: '2025-06-01T00:00:00Z' })
			]);

			await vacation.fetchRequests();

			expect(ids(vacation.pendingRequests)).toEqual(['pending']);
			expect(ids(vacation.upcomingRequests)).toEqual(['ongoing', 'ends-today', 'sooner', 'later']);
			expect(ids(vacation.pastRequests)).toEqual(['rejected', 'over']); // newest request first
		});

		it('counts a vacation as used from the day it starts, for this year only', async () => {
			serve([
				approved('over', '2025-06-02', '2025-06-04', 3),
				approved('starts-today', '2025-06-15', '2025-06-20', 5),
				approved('tomorrow', '2025-06-16', '2025-06-17', 2),
				approved('last-year', '2024-06-03', '2024-06-14', 10),
				mockRequest({ startDate: '2025-06-02', totalDays: 1 })
			]);

			await vacation.fetchRequests();

			expect(vacation.usedDays).toBe(8);
		});

		it("counts next year's approved vacations as upcoming: the balance already excludes them", async () => {
			serve([
				approved('this-year', '2025-07-07', '2025-07-10', 4),
				approved('next-year', '2026-01-05', '2026-01-10', 6),
				mockRequest({ startDate: '2025-07-01', totalDays: 1 })
			]);

			await vacation.fetchRequests();

			expect(vacation.upcomingDays).toBe(10);
		});
	});

	describe('createRequest', () => {
		it('shows the new request at once', async () => {
			serve([mockRequest()]);
			await vacation.fetchRequests();
			const created = mockRequest({ id: '2' });
			vi.mocked(vacationApi.create).mockResolvedValue(created);
			vi.mocked(vacationApi.list).mockReturnValue(new Promise(() => {})); // slow refresh

			await expect(vacation.createRequest(DATES)).resolves.toEqual(created);

			expect(vacationApi.create).toHaveBeenCalledWith(DATES);
			expect(ids(vacation.requests)).toEqual(['2', '1']);
		});

		it('shows it only once if a fetch already brought it', async () => {
			const pending = mockRequest({ totalDays: 3 });
			const answer = Promise.withResolvers<VacationRequest>();
			vi.mocked(vacationApi.create).mockReturnValue(answer.promise);
			const creating = vacation.createRequest(DATES);

			// Reviewed before the answer to its creation arrives
			serve([{ ...pending, startDate: '2025-06-02', status: 'approved' }]);
			await vacation.fetchRequests({ force: true });
			vi.mocked(vacationApi.list).mockRejectedValue(new Error('Network failure'));
			answer.resolve(pending);
			await creating;
			await settle();

			expect(vacation.requests).toMatchObject([{ id: '1', status: 'approved' }]);
			expect(vacation.usedDays).toBe(3);
		});

		it('updates the balance and the team calendar when it is approved immediately', async () => {
			await vacation.fetchRequests();
			const created = mockRequest({ status: 'approved' });
			vi.mocked(vacationApi.create).mockResolvedValue(created);
			serve([created], 15);

			await vacation.createRequest(DATES);
			await settle();

			expect(auth.user?.vacationBalance).toBe(15);
			expect(calendarApi.getMonth).toHaveBeenCalled();
		});

		it('leaves the team calendar alone while the request is pending', async () => {
			vi.mocked(vacationApi.create).mockResolvedValue(mockRequest());

			await vacation.createRequest(DATES);
			await settle();

			expect(calendarApi.getMonth).not.toHaveBeenCalled();
		});

		it('shows the current balance when it turns out to be too low', async () => {
			await vacation.fetchRequests();
			vi.mocked(vacationApi.create).mockRejectedValue(
				new ApiException('INSUFFICIENT_BALANCE', 'Not enough days', 422)
			);
			serve([], 3);

			await expect(vacation.createRequest(DATES)).rejects.toThrow('Not enough days');
			await settle();

			expect(auth.user?.vacationBalance).toBe(3);
		});
	});

	describe('cancelRequest', () => {
		beforeEach(async () => {
			serve([mockRequest(), mockRequest({ id: '2' })]);
			await vacation.fetchRequests();
		});

		it('removes the request at once, then picks up other changes', async () => {
			vi.mocked(vacationApi.cancel).mockResolvedValue(undefined);
			serve([mockRequest({ id: '2', status: 'approved' })], 15);

			await vacation.cancelRequest('1');

			expect(vacationApi.cancel).toHaveBeenCalledWith('1');
			expect(adminApi.pendingRequests).not.toHaveBeenCalled(); // for admins only
			expect(ids(vacation.pendingRequests)).toEqual(['2']);

			await settle();
			expect(ids(vacation.requests)).toEqual(['2']);
			expect(ids(vacation.upcomingRequests)).toEqual(['2']);
			expect(auth.user?.vacationBalance).toBe(15);
		});

		it('shows the decision when the request was reviewed in the meantime', async () => {
			vi.mocked(vacationApi.cancel).mockRejectedValue(
				new ApiException('CANNOT_CANCEL_APPROVED', 'Already approved', 409)
			);
			serve([mockRequest({ status: 'approved' }), mockRequest({ id: '2' })], 15);

			await expect(vacation.cancelRequest('1')).rejects.toThrow('Already approved');

			expect(ids(vacation.pendingRequests)).toEqual(['2']);
			expect(ids(vacation.upcomingRequests)).toEqual(['1']);
			expect(auth.user?.vacationBalance).toBe(15);
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(1); // the team sees it now
		});

		// Requested before the user became an admin; admins' own requests are never pending
		it.each(['has not been reviewed', 'was just rejected by someone else'])(
			'takes an own request that %s out of the review queue',
			async (state) => {
				vi.mocked(authApi.login).mockResolvedValue({
					token: 'token',
					user: { ...mockUser(20), role: 'admin' }
				});
				await auth.login('user@test.com', 'password');
				vi.mocked(adminApi.pendingRequests).mockResolvedValue({
					requests: [mockRequest()],
					total: 1
				});
				await admin.fetchPendingRequests();
				const conflict = new ApiException('CANNOT_CANCEL_REJECTED', 'Already rejected', 409);
				if (state === 'has not been reviewed') {
					vi.mocked(vacationApi.cancel).mockResolvedValue(undefined);
				} else {
					vi.mocked(vacationApi.cancel).mockRejectedValue(conflict);
				}
				vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [], total: 0 });

				await vacation.cancelRequest('1').catch((e) => expect(e).toBe(conflict));
				await settle();

				expect(admin.pendingRequests).toEqual([]);
			}
		);

		it('keeps the request when the server cannot be reached', async () => {
			vi.mocked(vacationApi.cancel).mockRejectedValue(new TypeError('Failed to fetch'));

			await expect(vacation.cancelRequest('1')).rejects.toThrow('Failed to fetch');

			expect(ids(vacation.pendingRequests)).toEqual(['1', '2']);
			expect(vacationApi.list).toHaveBeenCalledTimes(1);
		});
	});
});
