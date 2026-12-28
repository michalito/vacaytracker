import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mockBalance, mockYear } from '#lib/__mocks__/balance.js';
import type {
	ManagedUser,
	OwnVacationListResponse,
	User,
	VacationRequest
} from '#lib/types/index.js';

vi.mock('#lib/api/vacation.js', () => ({
	vacationApi: { list: vi.fn(), create: vi.fn(), cancel: vi.fn() }
}));
vi.mock('#lib/api/admin.js', () => ({
	adminApi: { listUsers: vi.fn(), pendingRequests: vi.fn() }
}));
vi.mock('#lib/api/auth.js', () => ({
	authApi: { login: vi.fn() }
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

const mockUser: User = {
	id: 'user-1',
	email: 'user@test.com',
	name: 'Test User',
	role: 'employee',
	emailPreferences: { vacationUpdates: true, weeklyDigest: true, teamNotifications: true }
};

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

	function answer(requests: VacationRequest[], daysLeft: number): OwnVacationListResponse {
		return {
			requests,
			total: requests.length,
			balances: [mockBalance({ total: daysLeft }), mockBalance({ from: '2027-01-01' })]
		};
	}

	/** What the server answers from now on */
	function serve(requests: VacationRequest[], daysLeft = 20): void {
		vi.mocked(vacationApi.list).mockResolvedValue(answer(requests, daysLeft));
	}

	const daysLeft = () => vacation.balances.at(0)?.left;

	async function signIn(user: User): Promise<void> {
		vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user });
		await auth.login(user.email, 'password');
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
		await signIn(mockUser);
		serve([]);
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	describe('fetchRequests', () => {
		it('loads the requests together with the balances', async () => {
			serve([mockRequest()], 12);
			expect(vacation.balances).toEqual([]);

			await vacation.fetchRequests();

			expect(vacation.requests).toEqual([mockRequest()]);
			expect(vacation.balances).toEqual(answer([], 12).balances);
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

		it('does not pretend that there are no requests when they cannot be loaded', async () => {
			vi.mocked(vacationApi.list).mockRejectedValue(new Error('Network failure'));

			await vacation.fetchRequests();

			expect(vacation.error).toBe('Network failure');
			expect(vacation.hasLoaded).toBe(false);
			expect(vacation.isLoading).toBe(false);
		});

		it('does not call data fresh after a failed refresh', async () => {
			serve([mockRequest()], 20);
			await vacation.fetchRequests();
			vi.mocked(vacationApi.list).mockRejectedValueOnce(new Error('Network failure'));
			await vacation.fetchRequests({ force: true });

			serve([mockRequest({ status: 'approved' })], 15);
			await vacation.fetchRequests();

			expect(daysLeft()).toBe(15);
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

		it.each([0, 2])(
			'does not take the balances of yesterday from the cache (answered after %i minutes)',
			async (minutes) => {
				vi.setSystemTime(new Date(2025, 5, 15, 23, 59));
				const yesterday = Promise.withResolvers<OwnVacationListResponse>();
				vi.mocked(vacationApi.list).mockReturnValueOnce(yesterday.promise);
				const loading = vacation.fetchRequests();
				vi.advanceTimersByTime(minutes * 60 * 1000);
				yesterday.resolve(answer([], 20));
				await loading;

				vi.setSystemTime(new Date(2025, 5, 16, 0, 2));
				await vacation.fetchRequests();

				expect(vacationApi.list).toHaveBeenCalledTimes(2);
			}
		);

		it('ignores an older answer that arrives after a newer one', async () => {
			const old = Promise.withResolvers<OwnVacationListResponse>();
			vi.mocked(vacationApi.list).mockReturnValueOnce(old.promise);
			const loading = vacation.fetchRequests();

			serve([mockRequest({ status: 'approved' })], 15);
			await vacation.fetchRequests({ force: true });
			old.resolve(answer([mockRequest()], 20));
			await loading;

			expect(vacation.requests[0].status).toBe('approved');
			expect(daysLeft()).toBe(15);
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
		});

		it('updates the balance and the team calendar when it is approved immediately', async () => {
			await vacation.fetchRequests();
			const created = mockRequest({ status: 'approved' });
			vi.mocked(vacationApi.create).mockResolvedValue(created);
			serve([created], 15);

			await vacation.createRequest(DATES);
			await settle();

			expect(daysLeft()).toBe(15);
			expect(calendarApi.getMonth).toHaveBeenCalled();
		});

		it("updates an admin's list of balances, also if it was read before the approval", async () => {
			const captain: User = { ...mockUser, role: 'admin' };
			await signIn(captain);
			const list = (left: number) => ({
				users: [
					{ ...captain, yearlyDays: null, balance: mockBalance({ total: left }) } as ManagedUser
				],
				pagination: { page: 1, limit: 20, total: 1, totalPages: 1 },
				vacationYear: mockYear,
				totalBalance: left
			});
			const before = Promise.withResolvers<ReturnType<typeof list>>();
			vi.mocked(adminApi.listUsers).mockReturnValueOnce(before.promise);
			const loading = admin.fetchUsers({ limit: 20 });
			vi.mocked(adminApi.listUsers).mockResolvedValue(list(15));
			const created = mockRequest({ status: 'approved' });
			vi.mocked(vacationApi.create).mockResolvedValue(created);
			serve([created], 15);

			await vacation.createRequest(DATES);
			await settle();
			before.resolve(list(20));
			await loading;

			expect(admin.users[0].balance.left).toBe(15);
			expect(admin.totalBalance).toBe(15);
		});

		it('leaves the team calendar alone while the request is pending', async () => {
			vi.mocked(vacationApi.create).mockResolvedValue(mockRequest());

			await vacation.createRequest(DATES);
			await settle();

			expect(calendarApi.getMonth).not.toHaveBeenCalled();
		});

		// The second one happens when an admin has changed the month in which vacation years start
		it.each([
			['INSUFFICIENT_BALANCE', 'Not enough days'],
			['TOO_FAR_AHEAD', 'Only until 30 June']
		])('shows the current balances when the server refuses with %s', async (code, message) => {
			await vacation.fetchRequests();
			vi.mocked(vacationApi.create).mockRejectedValue(new ApiException(code, message, 422));
			serve([], 3);

			await expect(vacation.createRequest(DATES)).rejects.toThrow(message);
			await settle();

			expect(daysLeft()).toBe(3);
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
			expect(daysLeft()).toBe(15);
		});

		it('shows the decision when the request was reviewed in the meantime', async () => {
			vi.mocked(vacationApi.cancel).mockRejectedValue(
				new ApiException('CANNOT_CANCEL_APPROVED', 'Already approved', 409)
			);
			serve([mockRequest({ status: 'approved' }), mockRequest({ id: '2' })], 15);

			await expect(vacation.cancelRequest('1')).rejects.toThrow('Already approved');

			expect(ids(vacation.pendingRequests)).toEqual(['2']);
			expect(ids(vacation.upcomingRequests)).toEqual(['1']);
			expect(daysLeft()).toBe(15);
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(1); // the team sees it now
		});

		// Requested before the user became an admin; admins' own requests are never pending
		describe('for an admin', () => {
			beforeEach(async () => {
				await signIn({ ...mockUser, role: 'admin' });
				vi.mocked(adminApi.pendingRequests).mockResolvedValueOnce({
					requests: [mockRequest()],
					total: 1
				});
				await admin.fetchPendingRequests();
				expect(ids(admin.pendingRequests)).toEqual(['1']);
				vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [], total: 0 });
			});

			it('takes the request out of the review queue', async () => {
				vi.mocked(vacationApi.cancel).mockResolvedValue(undefined);

				await vacation.cancelRequest('1');
				await settle();

				expect(admin.pendingRequests).toEqual([]);
			});

			it('shows an approval by another admin in the review queue and the balances', async () => {
				vi.mocked(adminApi.listUsers).mockResolvedValue({
					users: [],
					pagination: { page: 1, limit: 20, total: 0, totalPages: 0 },
					vacationYear: mockYear,
					totalBalance: 0
				});
				await admin.fetchUsers({ limit: 20 });
				const conflict = new ApiException('CANNOT_CANCEL_APPROVED', 'Already approved', 409);
				vi.mocked(vacationApi.cancel).mockRejectedValue(conflict);

				await expect(vacation.cancelRequest('1')).rejects.toBe(conflict);
				await settle();

				expect(admin.pendingRequests).toEqual([]);
				expect(adminApi.listUsers).toHaveBeenCalledTimes(2);
			});
		});

		it('keeps the request when the server cannot be reached', async () => {
			vi.mocked(vacationApi.cancel).mockRejectedValue(new TypeError('Failed to fetch'));

			await expect(vacation.cancelRequest('1')).rejects.toThrow('Failed to fetch');

			expect(ids(vacation.pendingRequests)).toEqual(['1', '2']);
			expect(vacationApi.list).toHaveBeenCalledTimes(1);
		});
	});
});
