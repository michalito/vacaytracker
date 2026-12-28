import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mockBalance, mockYear } from '#lib/__mocks__/balance.js';
import type {
	CreateUserForm,
	ManagedUser,
	SeenBalance,
	User,
	VacationRequest,
	Settings,
	OwnVacationListResponse,
	UserListResponse
} from '#lib/types/index.js';

// Mock the admin API -- hoisted above resetModules
vi.mock('#lib/api/admin.js', () => ({
	adminApi: {
		listUsers: vi.fn(),
		createUser: vi.fn(),
		getUser: vi.fn(),
		updateUser: vi.fn(),
		deleteUser: vi.fn(),
		setDaysLeft: vi.fn(),
		pendingRequests: vi.fn(),
		reviewRequest: vi.fn(),
		getSettings: vi.fn(),
		updateSettings: vi.fn(),
		sendNewsletter: vi.fn(),
		getNewsletterPreview: vi.fn(),
		sendTestEmail: vi.fn(),
		previewEmail: vi.fn()
	}
}));

vi.mock('#lib/api/auth.js', () => ({
	authApi: { login: vi.fn() }
}));
vi.mock('#lib/api/calendar.js', () => ({
	calendarApi: { getMonth: vi.fn() }
}));
vi.mock('#lib/api/vacation.js', () => ({
	vacationApi: { list: vi.fn() }
}));

const mockUser = (overrides: Partial<ManagedUser> = {}): ManagedUser => ({
	id: '1',
	email: 'user@test.com',
	name: 'Test User',
	role: 'employee',
	yearlyDays: null,
	balance: mockBalance({ total: 20 }),
	emailPreferences: {
		vacationUpdates: true,
		weeklyDigest: true,
		teamNotifications: true
	},
	...overrides
});

const withDaysLeft = (left: number, overrides: Partial<ManagedUser> = {}): ManagedUser =>
	mockUser({ balance: mockBalance({ total: left }), ...overrides });

const mockVacationRequest = (overrides: Partial<VacationRequest> = {}): VacationRequest => ({
	id: 'req1',
	userId: '1',
	userName: 'Test User',
	startDate: '2025-06-01',
	endDate: '2025-06-05',
	totalDays: 5,
	status: 'pending',
	createdAt: '2025-05-20T10:00:00Z',
	updatedAt: '2025-05-20T10:00:00Z',
	...overrides
});

const mockSettings: Settings = {
	id: 'settings-1',
	weekendPolicy: { excludeWeekends: true, excludedDays: [0, 6] },
	newsletter: { enabled: true, frequency: 'weekly', dayOfMonth: 1 },
	defaultVacationDays: 25,
	vacationResetMonth: 1,
	updatedAt: '2025-01-01T00:00:00Z'
};

// The balance that the admin corrects
const seen: SeenBalance = { from: '2026-01-01', left: 20 };

function usersAnswer(...users: ManagedUser[]): UserListResponse {
	return {
		users,
		pagination: { page: 1, limit: 20, total: users.length, totalPages: 1 },
		vacationYear: mockYear,
		totalBalance: users.reduce((sum, u) => sum + u.balance.left, 0)
	};
}

describe('admin store', () => {
	let admin: (typeof import('#lib/stores/admin.svelte.js'))['admin'];
	let auth: (typeof import('#lib/stores/auth.svelte.js'))['auth'];
	let calendar: (typeof import('#lib/stores/calendar.svelte.js'))['calendar'];
	let vacation: (typeof import('#lib/stores/vacation.svelte.js'))['vacation'];
	let adminApi: (typeof import('#lib/api/admin.js'))['adminApi'];
	let authApi: (typeof import('#lib/api/auth.js'))['authApi'];
	let calendarApi: (typeof import('#lib/api/calendar.js'))['calendarApi'];
	let vacationApi: (typeof import('#lib/api/vacation.js'))['vacationApi'];
	let ApiException: (typeof import('#lib/api/client.js'))['ApiException'];

	async function signIn(user: User): Promise<void> {
		vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user });
		await auth.login(user.email, 'password');
	}

	const ownAnswer = (daysLeft: number): OwnVacationListResponse => ({
		requests: [],
		total: 0,
		balances: [mockBalance({ total: daysLeft })]
	});

	/** What the server answers from now on to the signed-in admin who asks for their own data */
	function serveOwnBalance(daysLeft: number): void {
		vi.mocked(vacationApi.list).mockResolvedValue(ownAnswer(daysLeft));
	}

	/** The balance that the signed-in admin sees outside of the user list */
	const ownDaysLeft = () => vacation.balances.at(0)?.left;

	/** Lets fetches that were started in the background finish */
	async function settle(): Promise<void> {
		await vi.advanceTimersByTimeAsync(0);
	}

	beforeEach(async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date(2025, 5, 15)); // June 15, 2025
		vi.clearAllMocks();
		vi.resetModules();

		({ admin } = await import('#lib/stores/admin.svelte.js'));
		({ auth } = await import('#lib/stores/auth.svelte.js'));
		({ calendar } = await import('#lib/stores/calendar.svelte.js'));
		({ vacation } = await import('#lib/stores/vacation.svelte.js'));
		({ adminApi } = await import('#lib/api/admin.js'));
		({ authApi } = await import('#lib/api/auth.js'));
		({ calendarApi } = await import('#lib/api/calendar.js'));
		({ vacationApi } = await import('#lib/api/vacation.js'));
		({ ApiException } = await import('#lib/api/client.js'));

		vi.mocked(calendarApi.getMonth).mockResolvedValue({ vacations: [], month: 6, year: 2025 });
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	describe('fetchUsers', () => {
		it('fetches and stores users with pagination', async () => {
			const answer = {
				users: [mockUser(), mockUser({ id: '2', name: 'User Two' })],
				pagination: { page: 1, limit: 2, total: 9, totalPages: 5 },
				vacationYear: mockYear,
				totalBalance: 180
			};
			vi.mocked(adminApi.listUsers).mockResolvedValue(answer);

			await admin.fetchUsers();

			expect(adminApi.listUsers).toHaveBeenCalledTimes(1);
			expect(admin.users).toEqual(answer.users);
			expect(admin.pagination).toEqual(answer.pagination);
			expect(admin.totalBalance).toBe(180);
			expect(admin.isLoading).toBe(false);
			expect(admin.errors.users).toBeNull();
		});

		it('uses cache on second call without force', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));

			await admin.fetchUsers();
			expect(adminApi.listUsers).toHaveBeenCalledTimes(1);

			// Second call should be served from cache
			await admin.fetchUsers();
			expect(adminApi.listUsers).toHaveBeenCalledTimes(1);
		});

		// A new vacation year may have begun
		it('does not take the balances of yesterday from the cache', async () => {
			vi.setSystemTime(new Date(2025, 11, 31, 23, 59));
			const yesterday = Promise.withResolvers<UserListResponse>();
			vi.mocked(adminApi.listUsers).mockReturnValueOnce(yesterday.promise);
			const loading = admin.fetchUsers();
			vi.setSystemTime(new Date(2026, 0, 1));
			yesterday.resolve(usersAnswer(mockUser()));
			await loading;

			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));
			await admin.fetchUsers();

			expect(adminApi.listUsers).toHaveBeenCalledTimes(2);
		});

		it('force option bypasses cache', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));

			await admin.fetchUsers();
			expect(adminApi.listUsers).toHaveBeenCalledTimes(1);

			await admin.fetchUsers(undefined, { force: true });
			expect(adminApi.listUsers).toHaveBeenCalledTimes(2);
		});

		it('filtered requests with search/role bypass cache', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));

			// First default fetch
			await admin.fetchUsers();
			expect(adminApi.listUsers).toHaveBeenCalledTimes(1);

			// Filtered request always calls API even though default cache is valid
			await admin.fetchUsers({ search: 'alice' });
			expect(adminApi.listUsers).toHaveBeenCalledTimes(2);

			// Role filter also bypasses cache
			await admin.fetchUsers({ role: 'admin' });
			expect(adminApi.listUsers).toHaveBeenCalledTimes(3);
		});

		it('refetches the unfiltered list after a filtered fetch replaced it', async () => {
			const everyone = [mockUser({ id: '1' }), mockUser({ id: '2', role: 'admin' })];
			vi.mocked(adminApi.listUsers)
				.mockResolvedValueOnce(usersAnswer(...everyone))
				.mockResolvedValueOnce(usersAnswer(everyone[1]))
				.mockResolvedValueOnce(usersAnswer(...everyone));

			await admin.fetchUsers({ page: 1, limit: 10 });
			await admin.fetchUsers({ page: 1, limit: 10, role: 'admin' });
			// Back to "All Roles": must not be answered from the stale cache
			await admin.fetchUsers({ page: 1, limit: 10 });

			expect(adminApi.listUsers).toHaveBeenCalledTimes(3);
			expect(admin.users).toEqual(everyone);
		});

		it('does not reuse a cached list fetched with a different page size', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));

			await admin.fetchUsers({ limit: 1 }); // dashboard summary
			await admin.fetchUsers({ page: 1, limit: 10 }); // users page

			expect(adminApi.listUsers).toHaveBeenCalledTimes(2);
		});

		it('ignores an older query that answers after a newer one', async () => {
			const alice = mockUser({ name: 'Alice' });
			const old = Promise.withResolvers<UserListResponse>();
			vi.mocked(adminApi.listUsers).mockReturnValueOnce(old.promise);
			const summary = admin.fetchUsers({ limit: 1 }); // dashboard

			const everyone = usersAnswer(alice, mockUser({ id: '2', name: 'Bob' }));
			vi.mocked(adminApi.listUsers).mockResolvedValueOnce(everyone);
			await admin.fetchUsers({ limit: 20 }); // balances page
			old.resolve({
				...usersAnswer(alice),
				pagination: { page: 1, limit: 1, total: 2, totalPages: 2 }
			});
			await summary;

			expect(admin.users).toEqual(everyone.users);
			expect(admin.pagination).toEqual(everyone.pagination);
		});

		it('keeps loading until the newest query is answered, whatever happens to older ones', async () => {
			const old = Promise.withResolvers<UserListResponse>();
			const latest = Promise.withResolvers<UserListResponse>();
			vi.mocked(adminApi.listUsers)
				.mockReturnValueOnce(old.promise)
				.mockReturnValueOnce(latest.promise);
			const first = admin.fetchUsers({ limit: 1 });
			const second = admin.fetchUsers({ limit: 20 });

			old.reject(new Error('timeout'));
			await first;
			expect(admin.isLoading).toBe(true);
			expect(admin.errors.users).toBeNull();

			latest.resolve(usersAnswer(mockUser()));
			await second;
			expect(admin.isLoading).toBe(false);
			expect(admin.users).toHaveLength(1);
		});

		it('does not pass off another list as the one asked for, also when that fails', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValueOnce(usersAnswer(mockUser()));
			await admin.fetchUsers({ limit: 10, search: 'test' });
			expect(admin.totalBalance).toBe(20);
			const everyone = Promise.withResolvers<UserListResponse>();
			vi.mocked(adminApi.listUsers).mockReturnValueOnce(everyone.promise);

			const loading = admin.fetchUsers({ limit: 20 });
			const expectNothing = () => {
				expect(admin.users).toEqual([]);
				expect(admin.pagination.total).toBe(0);
				expect(admin.totalBalance).toBe(0);
			};
			expectNothing();
			expect(admin.isLoading).toBe(true);

			everyone.reject(new Error('Network failure'));
			await loading;
			expectNothing();
			expect(admin.isLoading).toBe(false);
			expect(admin.errors.users).toBe('Network failure');
		});

		it('keeps the list visible while it is refreshed, also when that fails', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));
			await admin.fetchUsers();
			vi.mocked(adminApi.listUsers).mockRejectedValueOnce(new Error('Network failure'));

			const refresh = admin.refreshUsers();
			expect(admin.isLoading).toBe(false);
			await refresh;

			expect(admin.errors.users).toBe('Network failure');
			expect(admin.users).toHaveLength(1);

			await admin.fetchUsers(); // not from the cache
			expect(admin.errors.users).toBeNull();
			expect(adminApi.listUsers).toHaveBeenCalledTimes(3);
		});

		it('moves to the last page when the requested one no longer exists', async () => {
			const pagination = { page: 2, limit: 10, total: 10, totalPages: 1 };
			const answer = usersAnswer(mockUser());
			vi.mocked(adminApi.listUsers)
				.mockResolvedValueOnce({ users: [], pagination, vacationYear: mockYear, totalBalance: 200 })
				.mockResolvedValueOnce(answer);

			await admin.fetchUsers({ page: 2, limit: 10, role: 'employee' });

			expect(adminApi.listUsers).toHaveBeenLastCalledWith({
				page: 1,
				limit: 10,
				role: 'employee'
			});
			expect(admin.users).toEqual(answer.users);
			expect(admin.isLoading).toBe(false);
		});

		it('stops at the first page when nobody matches', async () => {
			const pagination = { page: 1, limit: 10, total: 0, totalPages: 0 };
			vi.mocked(adminApi.listUsers).mockResolvedValue({
				users: [],
				pagination,
				vacationYear: mockYear,
				totalBalance: 0
			});

			await admin.fetchUsers({ page: 1, limit: 10, search: 'nobody' });

			expect(adminApi.listUsers).toHaveBeenCalledTimes(1);
		});

		it('asks again when the users change while the list is loading', async () => {
			const beforeEdit = Promise.withResolvers<UserListResponse>();
			vi.mocked(adminApi.listUsers).mockReturnValueOnce(beforeEdit.promise);
			const loading = admin.fetchUsers({ limit: 20 });
			const edited = withDaysLeft(7);
			vi.mocked(adminApi.setDaysLeft).mockResolvedValue(edited);
			vi.mocked(adminApi.listUsers).mockResolvedValueOnce(usersAnswer(edited));

			await admin.setDaysLeft('1', 7, seen);
			beforeEdit.resolve(usersAnswer(withDaysLeft(20)));
			await loading;
			await settle();

			expect(adminApi.listUsers).toHaveBeenLastCalledWith({ limit: 20 });
			expect(admin.users).toEqual([edited]);
			expect(admin.isLoading).toBe(false);
		});

		it('handles error and clears users', async () => {
			vi.mocked(adminApi.listUsers).mockRejectedValue(new Error('Network failure'));

			await admin.fetchUsers();

			expect(admin.errors.users).toBe('Network failure');
			expect(admin.users).toEqual([]);
			expect(admin.isLoading).toBe(false);
		});
	});

	describe('fetchPendingRequests', () => {
		it('fetches and stores pending requests', async () => {
			const requests = [
				mockVacationRequest({ id: 'req1' }),
				mockVacationRequest({ id: 'req2', userId: '2' })
			];

			vi.mocked(adminApi.pendingRequests).mockResolvedValue({
				requests,
				total: 2
			});

			await admin.fetchPendingRequests();

			expect(adminApi.pendingRequests).toHaveBeenCalledTimes(1);
			expect(admin.pendingRequests).toHaveLength(2);
			expect(admin.errors.pendingRequests).toBeNull();
		});

		it('uses cache on second call', async () => {
			vi.mocked(adminApi.pendingRequests).mockResolvedValue({
				requests: [mockVacationRequest()],
				total: 1
			});

			await admin.fetchPendingRequests();
			expect(adminApi.pendingRequests).toHaveBeenCalledTimes(1);

			await admin.fetchPendingRequests();
			expect(adminApi.pendingRequests).toHaveBeenCalledTimes(1);
		});

		it('keeps the requests it has when a refresh fails', async () => {
			vi.mocked(adminApi.pendingRequests).mockResolvedValueOnce({
				requests: [mockVacationRequest()],
				total: 1
			});
			await admin.fetchPendingRequests();
			vi.mocked(adminApi.pendingRequests).mockRejectedValue(
				new Error('Failed to fetch pending requests')
			);

			await admin.fetchPendingRequests({ force: true });

			expect(admin.errors.pendingRequests).toBe('Failed to fetch pending requests');
			expect(admin.pendingRequests).toHaveLength(1);

			// They may be outdated, so the next visit asks again
			vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [], total: 0 });
			await admin.fetchPendingRequests();
			expect(admin.pendingRequests).toHaveLength(0);
		});
	});

	describe('fetchSettings', () => {
		it('fetches and stores settings', async () => {
			vi.mocked(adminApi.getSettings).mockResolvedValue(mockSettings);

			await admin.fetchSettings();

			expect(adminApi.getSettings).toHaveBeenCalledTimes(1);
			expect(admin.settings).toEqual(mockSettings);
			expect(admin.errors.settings).toBeNull();
		});

		it('keeps the settings when a refresh fails, and tries again next time', async () => {
			vi.mocked(adminApi.getSettings).mockResolvedValue(mockSettings);
			await admin.fetchSettings();
			vi.mocked(adminApi.getSettings).mockRejectedValue(new Error('Failed to fetch settings'));

			await admin.fetchSettings({ force: true });

			expect(admin.errors.settings).toBe('Failed to fetch settings');
			expect(admin.settings).toEqual(mockSettings);

			vi.mocked(adminApi.getSettings).mockResolvedValue({ ...mockSettings, vacationResetMonth: 7 });
			await admin.fetchSettings();
			expect(admin.settings?.vacationResetMonth).toBe(7);
			expect(admin.errors.settings).toBeNull();
		});
	});

	describe('CRUD operations', () => {
		it('createUser calls API and reloads the list with its filter and totals', async () => {
			const captain = mockUser({ id: '1', role: 'admin' });
			const newUser = mockUser({ id: '2', name: 'New User', email: 'new@test.com' });
			const form = {
				email: 'new@test.com',
				password: 'pass123',
				name: 'New User',
				role: 'employee' as const
			};
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(captain));
			await admin.fetchUsers({ page: 1, limit: 10, role: 'admin' });
			vi.mocked(adminApi.createUser).mockResolvedValue(newUser);

			await expect(admin.createUser(form)).resolves.toEqual(newUser);
			await settle();

			expect(adminApi.createUser).toHaveBeenCalledWith(form);
			expect(adminApi.listUsers).toHaveBeenCalledTimes(2);
			expect(adminApi.listUsers).toHaveBeenLastCalledWith({ page: 1, limit: 10, role: 'admin' });
			expect(admin.users).toEqual([captain]); // the new employee does not match the filter
		});

		it('does not load a list that nobody has asked for', async () => {
			vi.mocked(adminApi.createUser).mockResolvedValue(mockUser());

			await admin.createUser({
				email: 'new@test.com',
				password: 'pass123',
				name: 'New User',
				role: 'employee'
			});

			expect(adminApi.listUsers).not.toHaveBeenCalled();
		});

		it('updateUser calls API and updates user in list', async () => {
			const user = mockUser({ id: '1', name: 'Original' });
			const updatedUser = mockUser({ id: '1', name: 'Updated' });

			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(user));
			await admin.fetchUsers();

			vi.mocked(adminApi.updateUser).mockResolvedValue(updatedUser);

			const result = await admin.updateUser('1', { name: 'Updated' });

			expect(adminApi.updateUser).toHaveBeenCalledWith('1', { name: 'Updated' });
			expect(result).toEqual(updatedUser);
			expect(admin.users[0].name).toBe('Updated');
		});

		it('deleteUser calls API and removes user from list', async () => {
			const user1 = mockUser({ id: '1', name: 'User One' });
			const user2 = mockUser({ id: '2', name: 'User Two' });

			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(user1, user2));
			await admin.fetchUsers();
			expect(admin.users).toHaveLength(2);

			vi.mocked(adminApi.deleteUser).mockResolvedValue(undefined);

			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(user2));

			await admin.deleteUser('1');

			expect(adminApi.deleteUser).toHaveBeenCalledWith('1');
			expect(admin.users).toEqual([user2]);
			await settle();
			expect(admin.pagination.total).toBe(1);
		});

		it('deleteUser reloads the pending requests, which were deleted with the user', async () => {
			vi.mocked(adminApi.pendingRequests).mockResolvedValueOnce({
				requests: [mockVacationRequest()],
				total: 1
			});
			await admin.fetchPendingRequests();
			vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [], total: 0 });
			vi.mocked(adminApi.deleteUser).mockResolvedValue(undefined);
			calendar.toggleUserFilter('1');
			calendar.toggleUserFilter('2');

			await admin.deleteUser('1');
			await settle();

			expect(admin.pendingRequests).toEqual([]);
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(1);
			expect([...calendar.selectedUserIds]).toEqual(['2']);
		});

		it('deleteUser reloads the list when the user is already gone', async () => {
			const user2 = mockUser({ id: '2' });
			vi.mocked(adminApi.listUsers).mockResolvedValueOnce(usersAnswer(mockUser(), user2));
			await admin.fetchUsers();
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(user2));
			vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [], total: 0 });
			const gone = new ApiException('USER_NOT_FOUND', 'User not found', 404);
			vi.mocked(adminApi.deleteUser).mockRejectedValue(gone);

			await expect(admin.deleteUser('1')).rejects.toBe(gone);

			expect(admin.users).toEqual([user2]);
			expect(adminApi.pendingRequests).toHaveBeenCalledTimes(1);
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(1);
		});

		it('reloads the list when a balance changed before it was corrected', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValueOnce(usersAnswer(mockUser()));
			await admin.fetchUsers();
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(withDaysLeft(17)));
			const changed = new ApiException('BALANCE_CHANGED', 'changed to 17', 409, {
				from: '2026-01-01',
				left: 17
			});
			vi.mocked(adminApi.setDaysLeft).mockRejectedValue(changed);

			await expect(admin.setDaysLeft('1', 22, seen)).rejects.toBe(changed);

			expect(admin.users[0].balance.left).toBe(17);
			expect(vacationApi.list).not.toHaveBeenCalled();
		});

		it('setDaysLeft calls API and updates user in list', async () => {
			const user = withDaysLeft(20, { id: '1' });
			const updatedUser = withDaysLeft(25, { id: '1' });

			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(user));
			await admin.fetchUsers();

			vi.mocked(adminApi.setDaysLeft).mockResolvedValue(updatedUser);

			const result = await admin.setDaysLeft('1', 25, seen);

			expect(adminApi.setDaysLeft).toHaveBeenCalledWith('1', 25, seen);
			expect(result).toEqual(updatedUser);
			expect(admin.users[0].balance.left).toBe(25);
		});

		it('keeps the figures in step with the rows when the refresh after a change fails', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValueOnce({
				...usersAnswer(mockUser(), withDaysLeft(5, { id: '2' })),
				pagination: { page: 1, limit: 2, total: 3, totalPages: 2 },
				vacationYear: mockYear,
				totalBalance: 35
			});
			await admin.fetchUsers();
			vi.mocked(adminApi.listUsers).mockRejectedValue(new Error('offline'));

			vi.mocked(adminApi.setDaysLeft).mockResolvedValue(withDaysLeft(22));
			await admin.setDaysLeft('1', 22, seen);
			await settle();
			expect(admin.errors.users).toBe('offline');
			expect(admin.users.map((u) => u.balance.left)).toEqual([22, 5]);
			expect(admin.totalBalance).toBe(37);

			vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests: [], total: 0 });
			vi.mocked(adminApi.deleteUser).mockResolvedValue(undefined);
			await admin.deleteUser('1');
			await settle();
			expect(admin.users).toHaveLength(1);
			expect(admin.pagination).toEqual({ page: 1, limit: 2, total: 2, totalPages: 1 });
			expect(admin.totalBalance).toBe(15);
		});

		it('does not mix the balances of two vacation years', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValueOnce(
				usersAnswer(withDaysLeft(25), withDaysLeft(25, { id: '2' }))
			);
			await admin.fetchUsers();
			// Corrected before the new year began, but the answer is late, and the refresh fails
			const balance = mockBalance({ from: '2025-01-01', to: '2025-12-31', total: 12 });
			vi.mocked(adminApi.setDaysLeft).mockResolvedValue({ ...mockUser(), balance });
			vi.mocked(adminApi.listUsers).mockRejectedValue(new Error('offline'));

			await admin.setDaysLeft('1', 12, { from: '2025-01-01', left: 20 });
			await settle();

			expect(admin.users.map((u) => u.balance.left)).toEqual([25, 25]);
			expect(admin.totalBalance).toBe(50);
			expect(admin.errors.users).toBe('offline');
		});

		it('reloads the vacation year when a user was meant for the one before', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));
			await admin.fetchUsers();
			expect(admin.vacationYear).toEqual(mockYear);
			const nextYear = { from: '2027-01-01', to: '2027-12-31' };
			vi.mocked(adminApi.listUsers).mockResolvedValue({ ...usersAnswer(), vacationYear: nextYear });
			const changed = new ApiException('BALANCE_CHANGED', 'another year', 409);
			vi.mocked(adminApi.createUser).mockRejectedValue(changed);

			await expect(admin.createUser({} as CreateUserForm)).rejects.toBe(changed);

			expect(admin.vacationYear).toEqual(nextYear);
		});

		it('shows a deduction that happened while the balance was being saved', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));
			await admin.fetchUsers();
			vi.mocked(adminApi.setDaysLeft).mockResolvedValue(withDaysLeft(25));
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(withDaysLeft(22)));

			await admin.setDaysLeft('1', 25, seen);
			await settle();

			expect(admin.users[0].balance.left).toBe(22);
			expect(admin.totalBalance).toBe(22);
		});
	});

	describe('changes to the signed-in admin', () => {
		const captain = mockUser({ role: 'admin' });

		it('updates the balance shown to an admin who edits their own', async () => {
			await signIn(captain);
			vi.mocked(adminApi.setDaysLeft).mockResolvedValue(withDaysLeft(7, { role: 'admin' }));
			serveOwnBalance(7);

			await admin.setDaysLeft('1', 7, seen);
			await settle();

			expect(ownDaysLeft()).toBe(7);
		});

		it('is not undone by a balance that was read before the edit', async () => {
			await signIn(captain);
			serveOwnBalance(7);
			const old = Promise.withResolvers<OwnVacationListResponse>();
			vi.mocked(vacationApi.list).mockReturnValueOnce(old.promise);
			const loading = vacation.fetchRequests();
			vi.mocked(adminApi.setDaysLeft).mockResolvedValue(withDaysLeft(7, { role: 'admin' }));

			await admin.setDaysLeft('1', 7, seen);
			await settle();
			old.resolve(ownAnswer(20));
			await loading;

			expect(ownDaysLeft()).toBe(7);
		});

		it('does not hide a booking made before the edit was confirmed', async () => {
			await signIn(captain);
			const saved = Promise.withResolvers<ManagedUser>();
			vi.mocked(adminApi.setDaysLeft).mockReturnValue(saved.promise);
			const editing = admin.setDaysLeft('1', 25, seen);

			// Three days are booked and approved while the answer to the edit is on its way
			serveOwnBalance(22);
			await vacation.fetchRequests({ force: true });
			saved.resolve(withDaysLeft(25, { role: 'admin' }));
			await editing;
			await settle();

			expect(ownDaysLeft()).toBe(22);
		});

		it('shows the current balance when it changed before the edit', async () => {
			await signIn(captain);
			serveOwnBalance(17);
			vi.mocked(adminApi.setDaysLeft).mockRejectedValue(
				new ApiException('BALANCE_CHANGED', 'changed to 17', 409, { from: '2026-01-01', left: 17 })
			);

			await expect(admin.setDaysLeft('1', 22, seen)).rejects.toThrow('changed to 17');

			expect(ownDaysLeft()).toBe(17);
		});

		it('leaves the signed-in admin alone when another user is edited', async () => {
			await signIn(mockUser({ role: 'admin', name: 'Captain' }));
			vi.mocked(adminApi.updateUser).mockResolvedValue(mockUser({ id: '2', name: 'Renamed' }));

			await admin.updateUser('2', { name: 'Renamed' });

			expect(auth.user?.name).toBe('Captain');
			expect(vacationApi.list).not.toHaveBeenCalled();
		});
	});

	describe('updateSettings', () => {
		it.each([{ defaultVacationDays: 30 }, { vacationResetMonth: 4 }])(
			'loads all balances again after %o',
			async (change) => {
				vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));
				await admin.fetchUsers();
				const updated = { ...mockSettings, ...change };
				vi.mocked(adminApi.updateSettings).mockResolvedValue(updated);
				vi.mocked(adminApi.getSettings).mockResolvedValue(updated);
				vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(withDaysLeft(30)));
				serveOwnBalance(31);

				await admin.updateSettings(change);
				await settle();

				expect(admin.settings).toEqual(updated);
				expect(admin.users[0].balance.left).toBe(30);
				expect(ownDaysLeft()).toBe(31);
			}
		);

		it('leaves the balances alone after other changes', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));
			await admin.fetchUsers();
			vi.mocked(adminApi.updateSettings).mockResolvedValue(mockSettings);
			vi.mocked(adminApi.getSettings).mockResolvedValue(mockSettings);

			await admin.updateSettings({ newsletter: { enabled: false } });
			await settle();

			expect(adminApi.listUsers).toHaveBeenCalledTimes(1);
			expect(vacationApi.list).not.toHaveBeenCalled();
		});
	});

	describe('reviewRequest', () => {
		const first = mockVacationRequest({ id: 'req1' });
		const second = mockVacationRequest({ id: 'req2' });

		function servePending(...requests: VacationRequest[]) {
			vi.mocked(adminApi.pendingRequests).mockResolvedValue({ requests, total: requests.length });
		}

		function pendingIds() {
			return admin.pendingRequests.map((r) => r.id);
		}

		beforeEach(async () => {
			servePending(first, second);
			await admin.fetchPendingRequests();
		});

		it('removes the reviewed request at once, then picks up new ones', async () => {
			const reviewed = { ...first, status: 'rejected' as const, rejectionReason: 'Team capacity' };
			vi.mocked(adminApi.reviewRequest).mockResolvedValue(reviewed);
			servePending(second, mockVacationRequest({ id: 'req3' }));

			const result = await admin.reviewRequest('req1', 'rejected', 'Team capacity');

			expect(adminApi.reviewRequest).toHaveBeenCalledWith('req1', 'rejected', 'Team capacity');
			expect(result).toEqual(reviewed);
			expect(pendingIds()).toEqual(['req2']);
			await settle();
			expect(pendingIds()).toEqual(['req2', 'req3']);
			expect(calendarApi.getMonth).not.toHaveBeenCalled(); // only approvals change it
		});

		it('refreshes balances and the team calendar after an approval', async () => {
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));
			await admin.fetchUsers();
			vi.mocked(adminApi.reviewRequest).mockResolvedValue({ ...first, status: 'approved' });

			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(withDaysLeft(15)));

			await admin.reviewRequest('req1', 'approved');
			await settle();

			expect(admin.users[0].balance.left).toBe(15);
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(1);
		});

		it("refreshes the admin's own requests and balance when they review their own", async () => {
			await signIn(withDaysLeft(20, { id: '1', role: 'admin' }));
			vi.mocked(adminApi.reviewRequest).mockResolvedValue({ ...first, status: 'approved' });
			serveOwnBalance(15);

			await admin.reviewRequest('req1', 'approved');
			await settle();

			expect(ownDaysLeft()).toBe(15);
		});

		it('drops a request that was cancelled or reviewed in the meantime', async () => {
			vi.mocked(adminApi.reviewRequest).mockRejectedValue(
				new ApiException('REQUEST_ALREADY_PROCESSED', 'Already processed', 409)
			);
			servePending(second);

			await expect(admin.reviewRequest('req1', 'approved')).rejects.toThrow('Already processed');

			expect(pendingIds()).toEqual(['req2']);
		});

		it('shows an approval by another admin everywhere', async () => {
			await signIn(withDaysLeft(20, { role: 'admin' }));
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(mockUser()));
			await admin.fetchUsers();
			vi.mocked(adminApi.reviewRequest).mockRejectedValue(
				new ApiException('REQUEST_ALREADY_PROCESSED', 'Already processed', 409)
			);
			const updated = withDaysLeft(15, { role: 'admin' });
			vi.mocked(adminApi.listUsers).mockResolvedValue(usersAnswer(updated));
			serveOwnBalance(15);

			await expect(admin.reviewRequest('req1', 'approved')).rejects.toThrow('Already processed');
			await settle();

			expect(admin.users[0].balance.left).toBe(15);
			expect(ownDaysLeft()).toBe(15);
			expect(calendarApi.getMonth).toHaveBeenCalledTimes(1);
		});

		it('keeps the request when the server cannot be reached', async () => {
			vi.mocked(adminApi.reviewRequest).mockRejectedValue(new TypeError('Failed to fetch'));

			await expect(admin.reviewRequest('req1', 'approved')).rejects.toThrow('Failed to fetch');

			expect(pendingIds()).toEqual(['req1', 'req2']);
			expect(adminApi.pendingRequests).toHaveBeenCalledTimes(1);
		});

		it('is not undone by an older list that arrives late', async () => {
			let answerOld!: (value: { requests: VacationRequest[]; total: number }) => void;
			vi.mocked(adminApi.pendingRequests).mockReturnValueOnce(new Promise((r) => (answerOld = r)));
			const old = admin.fetchPendingRequests({ force: true });
			vi.mocked(adminApi.reviewRequest).mockResolvedValue({ ...first, status: 'approved' });
			servePending(second);

			await admin.reviewRequest('req1', 'approved');
			await settle();
			answerOld({ requests: [first, second], total: 2 });
			await old;

			expect(pendingIds()).toEqual(['req2']);
		});
	});

	describe('updateSettings', () => {
		it('calls API and updates settings in store', async () => {
			const updatedSettings: Settings = {
				...mockSettings,
				defaultVacationDays: 30
			};

			vi.mocked(adminApi.updateSettings).mockResolvedValue(updatedSettings);
			vi.mocked(adminApi.getSettings).mockResolvedValue(updatedSettings);

			const result = await admin.updateSettings({ defaultVacationDays: 30 });

			expect(adminApi.updateSettings).toHaveBeenCalledWith({ defaultVacationDays: 30 });
			expect(result).toEqual(updatedSettings);
			expect(admin.settings).toEqual(updatedSettings);
		});

		it('makes up for a fetch that failed', async () => {
			vi.mocked(adminApi.getSettings).mockRejectedValue(new Error('offline'));
			await admin.fetchSettings();
			expect(admin.errors.settings).toBe('offline');

			vi.mocked(adminApi.updateSettings).mockResolvedValue(mockSettings);
			vi.mocked(adminApi.getSettings).mockResolvedValue(mockSettings);
			await admin.updateSettings({ defaultVacationDays: 25 });

			expect(admin.errors.settings).toBeNull();
		});

		it('ignores a fetch that started before the change', async () => {
			const old = Promise.withResolvers<Settings>();
			vi.mocked(adminApi.getSettings).mockReturnValueOnce(old.promise);
			const fetching = admin.fetchSettings();
			const updated = { ...mockSettings, defaultVacationDays: 30 };
			vi.mocked(adminApi.updateSettings).mockResolvedValue(updated);
			vi.mocked(adminApi.getSettings).mockResolvedValue(updated);
			await admin.updateSettings({ defaultVacationDays: 30 });

			old.resolve(mockSettings);
			await fetching;

			expect(admin.settings).toEqual(updated);
		});

		it('keeps the date of a newsletter that was sent while saving', async () => {
			const answer = Promise.withResolvers<Settings>();
			vi.mocked(adminApi.updateSettings).mockReturnValue(answer.promise);
			const saving = admin.updateSettings({ defaultVacationDays: 25 });
			const newsletter = { ...mockSettings.newsletter, lastSentAt: '2026-12-28T12:00:00Z' };
			vi.mocked(adminApi.sendNewsletter).mockResolvedValue({
				success: true,
				recipientCount: 1,
				message: ''
			});
			vi.mocked(adminApi.getSettings).mockResolvedValue({ ...mockSettings, newsletter });
			await admin.sendNewsletter('weekly');

			answer.resolve(mockSettings); // read before the newsletter was sent
			await saving;
			await settle();

			expect(admin.settings?.newsletter).toEqual(newsletter);
		});
	});

	it('sendNewsletter shows when the newsletter was last sent', async () => {
		vi.mocked(adminApi.getSettings).mockResolvedValue(mockSettings);
		await admin.fetchSettings();
		const answer = { success: true, recipientCount: 5, message: 'On its way' };
		vi.mocked(adminApi.sendNewsletter).mockResolvedValue(answer);
		const lastSentAt = '2026-12-28T09:00:00Z';
		vi.mocked(adminApi.getSettings).mockResolvedValue({
			...mockSettings,
			newsletter: { ...mockSettings.newsletter, lastSentAt }
		});

		expect(await admin.sendNewsletter('weekly')).toEqual(answer);

		expect(adminApi.sendNewsletter).toHaveBeenCalledWith('weekly');
		expect(admin.settings?.newsletter.lastSentAt).toBe(lastSentAt);
	});

	it('sendNewsletter loads the settings again if the frequency has changed', async () => {
		vi.mocked(adminApi.getSettings).mockResolvedValue(mockSettings);
		await admin.fetchSettings();
		const refusal = new ApiException('FREQUENCY_CHANGED', 'changed to a monthly one', 409);
		vi.mocked(adminApi.sendNewsletter).mockRejectedValue(refusal);
		vi.mocked(adminApi.getSettings).mockResolvedValue({
			...mockSettings,
			newsletter: { ...mockSettings.newsletter, frequency: 'monthly' }
		});

		await expect(admin.sendNewsletter('weekly')).rejects.toBe(refusal);

		expect(admin.settings?.newsletter.frequency).toBe('monthly');
	});
});
