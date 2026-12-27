import { adminApi } from '#lib/api/admin.js';
import { isStateConflict } from '#lib/api/client.js';
import { auth } from '#lib/stores/auth.svelte.js';
import { calendar } from '#lib/stores/calendar.svelte.js';
import { vacation } from '#lib/stores/vacation.svelte.js';
import type {
	User,
	Settings,
	VacationRequest,
	PaginationInfo,
	NewsletterPreview
} from '#lib/types/index.js';
import { createSequence } from '#lib/utils/sequence.js';

const CACHE_TTL = 5 * 60 * 1000; // 5 minutes

type Loadable = 'pendingRequests' | 'users' | 'settings';

interface UsersQuery {
	page?: number;
	limit?: number;
	role?: string;
	search?: string;
}

function createAdminStore() {
	let users = $state<User[]>([]);
	let pendingRequests = $state<VacationRequest[]>([]);
	let settings = $state<Settings | null>(null);
	let pagination = $state<PaginationInfo>({ page: 1, limit: 10, total: 0, totalPages: 0 });
	let totalBalance = $state(0);
	let isLoading = $state(false);
	// Why the last fetch of each kind failed; null if it did not
	const errors = $state<Record<Loadable, string | null>>({
		pendingRequests: null,
		users: null,
		settings: null
	});
	let newsletterPreview = $state<NewsletterPreview | null>(null);
	let isSendingNewsletter = $state(false);

	// When the data was loaded; null from the start of a fetch until it succeeds. Not reactive on
	// purpose: fetch* functions are commands, and an $effect that calls one must not re-run just
	// because the fetch refreshed the cache (that would refetch in a loop).
	const cachedAt: Record<Loadable, number | null> = {
		pendingRequests: null,
		users: null,
		settings: null
	};

	function isCacheValid(key: Loadable): boolean {
		const timestamp = cachedAt[key];
		return timestamp !== null && Date.now() - timestamp < CACHE_TTL;
	}

	const usersSequence = createSequence();
	const pendingSequence = createSequence();

	// The last query sent, and the key of the one whose results are currently in `users`. The cache
	// may only answer that exact query: after a filtered or differently-sized fetch, `users` no
	// longer holds the default list.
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
		usersQuery = params;
		cachedAt.users = null;
		errors.users = null;
		// The same list is refreshed in the background: it stays visible
		isLoading = key !== usersKey;
		try {
			const response = await adminApi.listUsers(params);
			if (!isLatest()) return;

			// The last page is gone, for example because its only user was deleted
			const lastPage = Math.max(1, response.pagination.totalPages);
			if ((params.page ?? 1) > lastPage) return fetchUsers({ ...params, page: lastPage }, options);

			users = response.users;
			pagination = response.pagination;
			totalBalance = response.totalBalance;
			usersKey = key;
			cachedAt.users = Date.now();
		} catch (e) {
			if (!isLatest()) return;
			console.error('Failed to fetch users:', e);
			errors.users = e instanceof Error ? e.message : 'Failed to fetch users';
			if (key !== usersKey) {
				users = [];
				usersKey = null;
			}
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
		cachedAt.pendingRequests = null;
		errors.pendingRequests = null;
		try {
			const response = await adminApi.pendingRequests();
			if (!isLatest()) return;
			pendingRequests = response.requests;
			cachedAt.pendingRequests = Date.now();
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

		errors.settings = null;
		try {
			settings = await adminApi.getSettings();
			cachedAt.settings = Date.now();
		} catch (e) {
			console.error('Failed to fetch settings:', e);
			errors.settings = e instanceof Error ? e.message : 'Failed to fetch settings';
			settings = null;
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

	function replaceUser(user: User) {
		users = users.map((u) => (u.id === user.id ? user : u));
		refreshUsers();
		// Admins can edit themselves. This answer may be older than the balance shown, for example
		// when a vacation was booked in the meantime, so the current one is fetched as well.
		if (user.id === auth.user?.id) {
			auth.updateUser(user);
			vacation.fetchRequests({ force: true });
		}
	}

	async function createUser(data: Parameters<typeof adminApi.createUser>[0]) {
		const user = await adminApi.createUser(data);
		refreshUsers();
		return user;
	}

	async function updateUser(id: string, data: Parameters<typeof adminApi.updateUser>[1]) {
		const user = await adminApi.updateUser(id, data);
		replaceUser(user);
		return user;
	}

	async function deleteUser(id: string) {
		await adminApi.deleteUser(id);
		users = users.filter((u) => u.id !== id);
		refreshUsers();
		// The user's requests are deleted with them
		fetchPendingRequests({ force: true });
		calendar.refresh();
	}

	async function updateBalance(id: string, balance: number) {
		const user = await adminApi.updateBalance(id, balance);
		replaceUser(user);
		return user;
	}

	async function resetAllBalances() {
		const result = await adminApi.resetAllBalances();
		refreshUsers();
		return result;
	}

	async function updateSettings(data: Parameters<typeof adminApi.updateSettings>[0]) {
		settings = await adminApi.updateSettings(data);
		return settings;
	}

	async function fetchNewsletterPreview() {
		try {
			newsletterPreview = await adminApi.getNewsletterPreview();
			return newsletterPreview;
		} catch (e) {
			console.error('Failed to fetch newsletter preview:', e);
			newsletterPreview = null;
			throw e;
		}
	}

	async function sendNewsletter() {
		isSendingNewsletter = true;
		try {
			const response = await adminApi.sendNewsletter();
			// Refresh settings to get updated lastSentAt
			await fetchSettings();
			return response;
		} finally {
			isSendingNewsletter = false;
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
		get isLoading() {
			return isLoading;
		},
		get errors() {
			return errors;
		},
		get newsletterPreview() {
			return newsletterPreview;
		},
		get isSendingNewsletter() {
			return isSendingNewsletter;
		},
		fetchUsers,
		refreshUsers,
		fetchPendingRequests,
		fetchSettings,
		createUser,
		updateUser,
		deleteUser,
		updateBalance,
		resetAllBalances,
		updateSettings,
		fetchNewsletterPreview,
		sendNewsletter,
		reviewRequest
	};
}

export const admin = createAdminStore();
