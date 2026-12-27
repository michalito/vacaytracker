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
	let isLoading = $state(false);
	let error = $state<string | null>(null);
	let newsletterPreview = $state<NewsletterPreview | null>(null);
	let isSendingNewsletter = $state(false);

	// When the data was loaded; null if it has to be loaded again. Not reactive on purpose: fetch*
	// functions are commands, and an $effect that calls one must not re-run just because the fetch
	// refreshed the cache (that would refetch in a loop).
	const cachedAt: Record<'pendingRequests' | 'users' | 'settings', number | null> = {
		pendingRequests: null,
		users: null,
		settings: null
	};

	function isCacheValid(key: keyof typeof cachedAt): boolean {
		const timestamp = cachedAt[key];
		return timestamp !== null && Date.now() - timestamp < CACHE_TTL;
	}

	const usersSequence = createSequence();
	const pendingSequence = createSequence();

	// The last query sent, and the key of the one whose results are currently in `users`. The cache
	// may only answer that exact query: after a filtered or differently-sized fetch, `users` no
	// longer holds the default list.
	let lastUsersQuery: UsersQuery | undefined;
	let usersKey: string | null = null;

	function usersQueryKey(params?: UsersQuery): string {
		return JSON.stringify([
			params?.page ?? 1,
			params?.limit ?? null,
			params?.role ?? '',
			params?.search ?? ''
		]);
	}

	async function fetchUsers(params?: UsersQuery, options?: { force?: boolean }) {
		// Filtered queries always hit the API; unfiltered ones may be served from cache
		const key = usersQueryKey(params);
		const cacheable = !params?.search && !params?.role;

		if (!options?.force && cacheable && key === usersKey && isCacheValid('users')) {
			// An older query that is still on its way must not replace this answer
			usersSequence.next();
			isLoading = false;
			return;
		}

		const isLatest = usersSequence.next();
		lastUsersQuery = params;
		isLoading = true;
		error = null;
		try {
			const response = await adminApi.listUsers(params);
			if (!isLatest()) return;
			users = response.users;
			pagination = response.pagination;
			usersKey = key;
			cachedAt.users = Date.now();
		} catch (e) {
			if (!isLatest()) return;
			console.error('Failed to fetch users:', e);
			error = e instanceof Error ? e.message : 'Failed to fetch users';
			users = [];
			usersKey = null;
		} finally {
			if (isLatest()) isLoading = false;
		}
	}

	// Call after every change to the users. A list that is still on its way may have been read
	// before the change, so it is fetched again.
	function invalidateUsers() {
		cachedAt.users = null;
		if (isLoading) fetchUsers(lastUsersQuery);
	}

	async function fetchPendingRequests(options?: { force?: boolean }) {
		if (!options?.force && isCacheValid('pendingRequests')) {
			return;
		}

		// Every review starts a new fetch, so an older one that answers late is outdated: it
		// would bring back a request that has just been reviewed
		const isLatest = pendingSequence.next();
		cachedAt.pendingRequests = null;

		error = null;
		try {
			const response = await adminApi.pendingRequests();
			if (!isLatest()) return;
			pendingRequests = response.requests;
			cachedAt.pendingRequests = Date.now();
		} catch (e) {
			if (!isLatest()) return;
			console.error('Failed to fetch pending requests:', e);
			error = e instanceof Error ? e.message : 'Failed to fetch pending requests';
		}
	}

	async function fetchSettings(options?: { force?: boolean }) {
		if (!options?.force && isCacheValid('settings')) {
			return;
		}

		error = null;
		try {
			settings = await adminApi.getSettings();
			cachedAt.settings = Date.now();
		} catch (e) {
			console.error('Failed to fetch settings:', e);
			error = e instanceof Error ? e.message : 'Failed to fetch settings';
			settings = null;
		}
	}

	async function reviewRequest(
		id: string,
		status: 'approved' | 'rejected',
		reason?: string
	): Promise<VacationRequest> {
		try {
			const reviewed = await adminApi.reviewRequest(id, status, reason);
			pendingRequests = pendingRequests.filter((r) => r.id !== id);
			fetchPendingRequests({ force: true });

			if (status === 'approved') {
				invalidateUsers(); // the employee's balance
				calendar.refresh();
			}
			if (reviewed.userId === auth.user?.id) vacation.fetchRequests({ force: true });
			return reviewed;
		} catch (e) {
			// Probably cancelled or already reviewed: drop it from the list
			if (isStateConflict(e)) await fetchPendingRequests({ force: true });
			throw e;
		}
	}

	function replaceUser(user: User) {
		users = users.map((u) => (u.id === user.id ? user : u));
		invalidateUsers();
		// Admins can edit themselves
		if (user.id === auth.user?.id) auth.updateUser(user);
	}

	async function createUser(data: Parameters<typeof adminApi.createUser>[0]) {
		const user = await adminApi.createUser(data);
		users = [user, ...users];
		invalidateUsers();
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
		invalidateUsers();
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
		invalidateUsers();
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
		get isLoading() {
			return isLoading;
		},
		get error() {
			return error;
		},
		get newsletterPreview() {
			return newsletterPreview;
		},
		get isSendingNewsletter() {
			return isSendingNewsletter;
		},
		fetchUsers,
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
