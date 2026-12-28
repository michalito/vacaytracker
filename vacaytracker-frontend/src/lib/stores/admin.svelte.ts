import { adminApi } from '#lib/api/admin.js';
import { isStateConflict } from '#lib/api/client.js';
import { auth } from '#lib/stores/auth.svelte.js';
import { calendar } from '#lib/stores/calendar.svelte.js';
import { vacation } from '#lib/stores/vacation.svelte.js';
import type {
	ManagedUser,
	PaginationInfo,
	SeenBalance,
	Settings,
	VacationRequest,
	VacationYear
} from '#lib/types/index.js';
import { isFresh } from '#lib/utils/cache.js';
import { createSequence } from '#lib/utils/sequence.js';

const NO_PAGES: PaginationInfo = { page: 1, limit: 10, total: 0, totalPages: 0 };

type Loadable = 'pendingRequests' | 'users' | 'settings';

interface UsersQuery {
	page?: number;
	limit?: number;
	role?: string;
	search?: string;
}

function createAdminStore() {
	let users = $state<ManagedUser[]>([]);
	let pendingRequests = $state<VacationRequest[]>([]);
	let settings = $state<Settings | null>(null);
	let pagination = $state<PaginationInfo>(NO_PAGES);
	let totalBalance = $state(0);
	// Of the balances. The same for every query, so it stays while another list is loaded.
	let vacationYear = $state<VacationYear | null>(null);
	let isLoading = $state(false);
	// Why the last fetch of each kind failed; null if it did not
	const errors = $state<Record<Loadable, string | null>>({
		pendingRequests: null,
		users: null,
		settings: null
	});

	// When the data was asked for; null from the start of a fetch until it succeeds. Not reactive on
	// purpose: fetch* functions are commands, and an $effect that calls one must not re-run just
	// because the fetch refreshed the cache (that would refetch in a loop).
	const cachedAt: Record<Loadable, number | null> = {
		pendingRequests: null,
		users: null,
		settings: null
	};

	function isCacheValid(key: Loadable): boolean {
		const timestamp = cachedAt[key];
		return timestamp !== null && isFresh(timestamp);
	}

	const usersSequence = createSequence();
	const pendingSequence = createSequence();
	const settingsSequence = createSequence();

	// The last query sent, and the key of the one that `users`, `pagination` and `totalBalance`
	// answer; null while they are empty. The cache may only answer that exact query.
	let usersQuery: UsersQuery | null = null;
	let usersKey: string | null = null;

	function usersQueryKey(params: UsersQuery): string {
		return JSON.stringify([
			params.page ?? 1,
			params.limit ?? null,
			params.role ?? '',
			params.search ?? ''
		]);
	}

	async function fetchUsers(params: UsersQuery = {}, options?: { force?: boolean }): Promise<void> {
		// Filtered queries always hit the API; unfiltered ones may be served from cache
		const key = usersQueryKey(params);
		const cacheable = !params.search && !params.role;

		if (!options?.force && cacheable && key === usersKey && isCacheValid('users')) {
			return;
		}

		const isLatest = usersSequence.next();
		const requestedAt = Date.now();
		usersQuery = params;
		cachedAt.users = null;
		errors.users = null;
		// The same list is refreshed in the background and stays visible. Another one must not be
		// mistaken for the answer to this query, neither until it arrives nor if it never does.
		if (key !== usersKey) {
			users = [];
			pagination = NO_PAGES;
			totalBalance = 0;
			usersKey = null;
		}
		isLoading = usersKey === null;
		try {
			const response = await adminApi.listUsers(params);
			if (!isLatest()) return;

			// The last page is gone, for example because its only user was deleted
			const lastPage = Math.max(1, response.pagination.totalPages);
			if ((params.page ?? 1) > lastPage) return fetchUsers({ ...params, page: lastPage }, options);

			users = response.users;
			pagination = response.pagination;
			totalBalance = response.totalBalance;
			vacationYear = response.vacationYear;
			usersKey = key;
			cachedAt.users = requestedAt;
		} catch (e) {
			if (!isLatest()) return;
			console.error('Failed to fetch users:', e);
			errors.users = e instanceof Error ? e.message : 'Failed to fetch users';
		} finally {
			if (isLatest()) isLoading = false;
		}
	}

	// Call after every change to the users. Besides the changed user itself, it may affect the
	// totals and who matches the filter, and a list still on its way may not include it yet.
	async function refreshUsers(): Promise<void> {
		if (usersQuery) await fetchUsers(usersQuery, { force: true });
	}

	async function fetchPendingRequests(options?: { force?: boolean }) {
		if (!options?.force && isCacheValid('pendingRequests')) {
			return;
		}

		// Every review starts a new fetch, so an older one that answers late is outdated: it
		// would bring back a request that has just been reviewed
		const isLatest = pendingSequence.next();
		const requestedAt = Date.now();
		cachedAt.pendingRequests = null;
		errors.pendingRequests = null;
		try {
			const response = await adminApi.pendingRequests();
			if (!isLatest()) return;
			pendingRequests = response.requests;
			cachedAt.pendingRequests = requestedAt;
		} catch (e) {
			if (!isLatest()) return;
			console.error('Failed to fetch pending requests:', e);
			errors.pendingRequests = e instanceof Error ? e.message : 'Failed to fetch pending requests';
		}
	}

	async function fetchSettings(options?: { force?: boolean }) {
		if (!options?.force && isCacheValid('settings')) {
			return;
		}

		const isLatest = settingsSequence.next();
		const requestedAt = Date.now();
		cachedAt.settings = null;
		errors.settings = null;
		try {
			const response = await adminApi.getSettings();
			if (!isLatest()) return;
			settings = response;
			cachedAt.settings = requestedAt;
		} catch (e) {
			if (!isLatest()) return;
			console.error('Failed to fetch settings:', e);
			errors.settings = e instanceof Error ? e.message : 'Failed to fetch settings';
		}
	}

	// An approval changes the balance of the employee and the team calendar, a rejection does not
	async function refreshAfterReview(employeeId?: string, maybeApproved = true): Promise<void> {
		if (maybeApproved) {
			refreshUsers();
			calendar.refresh();
		}
		if (employeeId && employeeId === auth.user?.id) vacation.fetchRequests({ force: true });
		await fetchPendingRequests({ force: true });
	}

	async function reviewRequest(
		id: string,
		status: 'approved' | 'rejected',
		reason?: string
	): Promise<VacationRequest> {
		const employeeId = pendingRequests.find((r) => r.id === id)?.userId;
		try {
			const reviewed = await adminApi.reviewRequest(id, status, reason);
			pendingRequests = pendingRequests.filter((r) => r.id !== id);
			refreshAfterReview(employeeId, status === 'approved');
			return reviewed;
		} catch (e) {
			// Probably cancelled, or reviewed by someone else
			if (isStateConflict(e)) await refreshAfterReview(employeeId);
			throw e;
		}
	}

	// Admins can edit themselves, and their own balance is shown outside the user list as well
	async function refreshAfterEdit(id: string): Promise<void> {
		await Promise.all([
			refreshUsers(),
			id === auth.user?.id && vacation.fetchRequests({ force: true })
		]);
	}

	// Shows a change at once. The figures follow the rows, in case the refresh after it fails.
	function replaceUser(id: string, user: ManagedUser | null): void {
		const previous = users.find((u) => u.id === id);
		if (!previous) return;
		// A new vacation year has begun. Only the refresh can bring the others' new balances.
		if (user && user.balance.from !== previous.balance.from) return;
		users = user ? users.map((u) => (u.id === id ? user : u)) : users.filter((u) => u.id !== id);
		totalBalance += (user?.balance.left ?? 0) - previous.balance.left;
		if (!user) {
			const total = pagination.total - 1;
			pagination = { ...pagination, total, totalPages: Math.ceil(total / pagination.limit) };
		}
	}

	async function saveUser(id: string, saving: Promise<ManagedUser>): Promise<ManagedUser> {
		try {
			const user = await saving;
			replaceUser(id, user);
			if (id === auth.user?.id) auth.updateUser(user);
			refreshAfterEdit(id);
			return user;
		} catch (e) {
			// Probably deleted, or the balance has changed
			if (isStateConflict(e)) await refreshAfterEdit(id);
			throw e;
		}
	}

	async function createUser(data: Parameters<typeof adminApi.createUser>[0]) {
		try {
			const user = await adminApi.createUser(data);
			refreshUsers();
			return user;
		} catch (e) {
			// Another admin was faster, or a new vacation year has begun
			if (isStateConflict(e)) await refreshUsers();
			throw e;
		}
	}

	function updateUser(id: string, data: Parameters<typeof adminApi.updateUser>[1]) {
		return saveUser(id, adminApi.updateUser(id, data));
	}

	function setDaysLeft(id: string, daysLeft: number, seen: SeenBalance) {
		return saveUser(id, adminApi.setDaysLeft(id, daysLeft, seen));
	}

	async function setPassword(id: string, password: string): Promise<void> {
		try {
			await adminApi.setPassword(id, password);
		} catch (e) {
			// Probably deleted by someone else
			if (isStateConflict(e)) await refreshUsers();
			throw e;
		}
	}

	// The user's requests are deleted with them
	async function refreshAfterDelete(id: string): Promise<void> {
		await Promise.all([
			refreshUsers(),
			fetchPendingRequests({ force: true }),
			calendar.removeUser(id)
		]);
	}

	async function deleteUser(id: string) {
		try {
			await adminApi.deleteUser(id);
			replaceUser(id, null);
			refreshAfterDelete(id);
		} catch (e) {
			// Probably deleted by someone else
			if (isStateConflict(e)) await refreshAfterDelete(id);
			throw e;
		}
	}

	async function updateSettings(data: Parameters<typeof adminApi.updateSettings>[0]) {
		const updated = await adminApi.updateSettings(data);
		settings = updated;
		// Something else, like sending the newsletter, may have changed them in the meantime
		fetchSettings({ force: true });
		// Everybody's balance is computed from these two
		if (data.defaultVacationDays !== undefined || data.vacationResetMonth !== undefined) {
			refreshUsers();
			vacation.fetchRequests({ force: true });
		}
		return updated;
	}

	async function sendNewsletter(expectedFrequency: Parameters<typeof adminApi.sendNewsletter>[0]) {
		try {
			const response = await adminApi.sendNewsletter(expectedFrequency);
			// They include when the newsletter was last sent
			await fetchSettings({ force: true });
			return response;
		} catch (e) {
			// Another admin has changed the frequency
			if (isStateConflict(e)) await fetchSettings({ force: true });
			throw e;
		}
	}

	return {
		get users() {
			return users;
		},
		get pendingRequests() {
			return pendingRequests;
		},
		get settings() {
			return settings;
		},
		get pagination() {
			return pagination;
		},
		get totalBalance() {
			return totalBalance;
		},
		get vacationYear() {
			return vacationYear;
		},
		get isLoading() {
			return isLoading;
		},
		get errors() {
			return errors;
		},
		fetchUsers,
		refreshUsers,
		fetchPendingRequests,
		fetchSettings,
		createUser,
		updateUser,
		setPassword,
		deleteUser,
		setDaysLeft,
		updateSettings,
		sendNewsletter,
		reviewRequest
	};
}

export const admin = createAdminStore();
