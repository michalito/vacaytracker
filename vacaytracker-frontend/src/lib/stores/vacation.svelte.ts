import { isStateConflict } from '#lib/api/client.js';
import { vacationApi } from '#lib/api/vacation.js';
// admin and vacation import each other: a change to an admin's own request concerns both. That
// is safe as long as they only use each other inside functions.
import { admin } from '#lib/stores/admin.svelte.js';
import { auth } from '#lib/stores/auth.svelte.js';
import { calendar } from '#lib/stores/calendar.svelte.js';
import { clock } from '#lib/stores/clock.svelte.js';
import type { Balance, CreateVacationForm, VacationRequest } from '#lib/types/index.js';
import { createSequence } from '#lib/utils/sequence.js';

const CACHE_TTL = 5 * 60 * 1000; // 5 minutes

/**
 * The signed-in user's own requests and balances. A review changes both, so the API answers with
 * both and every fetch updates both.
 */
function createVacationStore() {
	let requests = $state<VacationRequest[]>([]);
	// Of the current vacation year and the next; empty until they are loaded
	let balances = $state<Balance[]>([]);
	let hasLoaded = $state(false);
	let isLoading = $state(false);
	let error = $state<string | null>(null);
	let cachedAt: number | null = null;
	let cachedOn = '';
	const fetchSequence = createSequence();

	const today = $derived(clock.today);

	const pendingRequests = $derived(requests.filter((r) => r.status === 'pending'));

	// Approved vacations that are not over, so an ongoing one comes first
	const upcomingRequests = $derived(
		requests
			.filter((r) => r.status === 'approved' && r.endDate >= today)
			.sort((a, b) => a.startDate.localeCompare(b.startDate))
	);

	// Completed vacations and all rejected requests
	const pastRequests = $derived(
		requests
			.filter((r) => r.status === 'rejected' || (r.status === 'approved' && r.endDate < today))
			.sort((a, b) => b.createdAt.localeCompare(a.createdAt))
	);

	// A new day moves days from upcoming to used, or starts a new vacation year
	function isCacheValid(): boolean {
		return cachedAt !== null && Date.now() - cachedAt < CACHE_TTL && cachedOn === clock.today;
	}

	async function fetchRequests(options?: { force?: boolean }): Promise<void> {
		if (!options?.force && isCacheValid()) return;

		// Every change below starts a new fetch, so an older one that answers late is outdated
		const isLatest = fetchSequence.next();
		// The answer may arrive after midnight, but is from before
		const day = clock.today;
		cachedAt = null;
		error = null;
		// Later fetches refresh in the background: the current list stays visible
		isLoading = !hasLoaded;
		try {
			const response = await vacationApi.list();
			if (!isLatest()) return;
			requests = response.requests;
			balances = response.balances;
			hasLoaded = true;
			cachedAt = Date.now();
			cachedOn = day;
		} catch (e) {
			if (!isLatest()) return;
			console.error('Failed to fetch requests and balances:', e);
			error = e instanceof Error ? e.message : 'Failed to fetch requests';
		} finally {
			if (isLatest()) isLoading = false;
		}
	}

	// Someone who became an admin can have a pending request from before, which they and the other
	// admins are asked to review
	function refreshReviewQueue(): void {
		if (auth.isAdmin) admin.fetchPendingRequests({ force: true });
	}

	// An approval of an own request also shows in the team calendar and an admin's list of balances
	function refreshAfterApproval(): void {
		calendar.refresh();
		if (auth.isAdmin) admin.refreshUsers();
	}

	// The server refused a change because this page was out of date, for example after a review
	async function reloadAfterConflict(): Promise<void> {
		refreshAfterApproval();
		refreshReviewQueue();
		await fetchRequests({ force: true });
	}

	async function createRequest(data: CreateVacationForm): Promise<VacationRequest> {
		try {
			const created = await vacationApi.create(data);
			// A fetch that ran at the same time may have brought it already
			if (!requests.some((r) => r.id === created.id)) requests = [created, ...requests];
			fetchRequests({ force: true });
			// Requests from admins are approved immediately
			if (created.status === 'approved') refreshAfterApproval();
			return created;
		} catch (e) {
			if (isStateConflict(e)) reloadAfterConflict();
			throw e;
		}
	}

	async function cancelRequest(id: string): Promise<void> {
		try {
			await vacationApi.cancel(id);
			requests = requests.filter((r) => r.id !== id);
			refreshReviewQueue();
			fetchRequests({ force: true });
		} catch (e) {
			if (isStateConflict(e)) await reloadAfterConflict();
			throw e;
		}
	}

	return {
		get requests() {
			return requests;
		},
		get balances() {
			return balances;
		},
		get pendingRequests() {
			return pendingRequests;
		},
		get upcomingRequests() {
			return upcomingRequests;
		},
		get pastRequests() {
			return pastRequests;
		},
		get hasLoaded() {
			return hasLoaded;
		},
		get isLoading() {
			return isLoading;
		},
		get error() {
			return error;
		},
		fetchRequests,
		createRequest,
		cancelRequest
	};
}

export const vacation = createVacationStore();
