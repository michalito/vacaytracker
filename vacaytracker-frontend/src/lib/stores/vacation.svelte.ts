import { isStateConflict } from '#lib/api/client.js';
import { vacationApi } from '#lib/api/vacation.js';
// admin and vacation import each other: a change to an admin's own request concerns both. That
// is safe as long as they only use each other inside functions.
import { admin } from '#lib/stores/admin.svelte.js';
import { auth } from '#lib/stores/auth.svelte.js';
import { calendar } from '#lib/stores/calendar.svelte.js';
import { clock } from '#lib/stores/clock.svelte.js';
import type { CreateVacationForm, VacationRequest } from '#lib/types/index.js';
import { createSequence } from '#lib/utils/sequence.js';

const CACHE_TTL = 5 * 60 * 1000; // 5 minutes

/**
 * The signed-in user's own requests. The days they have left are `auth.user.vacationBalance`.
 * A review changes both, so the API answers with both and every fetch updates both.
 */
function createVacationStore() {
	let requests = $state<VacationRequest[]>([]);
	let hasLoaded = $state(false);
	let isLoading = $state(false);
	let error = $state<string | null>(null);
	let cachedAt: number | null = null;
	const fetchSequence = createSequence();

	const today = $derived(clock.today);

	const pendingRequests = $derived(requests.filter((r) => r.status === 'pending'));
	const approvedRequests = $derived(requests.filter((r) => r.status === 'approved'));

	// Approved vacations of this year that have started
	const usedDays = $derived(
		approvedRequests
			.filter((r) => r.startDate <= today && r.startDate.slice(0, 4) === today.slice(0, 4))
			.reduce((sum, r) => sum + r.totalDays, 0)
	);

	// Approved vacations that have not started. Next year's count too: their days are already
	// deducted from the balance.
	const upcomingDays = $derived(
		approvedRequests.filter((r) => r.startDate > today).reduce((sum, r) => sum + r.totalDays, 0)
	);

	// Approved vacations that are not over, so an ongoing one comes first
	const upcomingRequests = $derived(
		approvedRequests
			.filter((r) => r.endDate >= today)
			.sort((a, b) => a.startDate.localeCompare(b.startDate))
	);

	// Completed vacations and all rejected requests
	const pastRequests = $derived(
		requests
			.filter((r) => r.status === 'rejected' || (r.status === 'approved' && r.endDate < today))
			.sort((a, b) => b.createdAt.localeCompare(a.createdAt))
	);

	async function fetchRequests(options?: { force?: boolean }): Promise<void> {
		if (!options?.force && cachedAt !== null && Date.now() - cachedAt < CACHE_TTL) return;

		// Every change below starts a new fetch, so an older one that answers late is outdated
		const isLatest = fetchSequence.next();
		cachedAt = null;
		error = null;
		// Later fetches refresh in the background: the current list stays visible
		isLoading = !hasLoaded;
		try {
			const response = await vacationApi.list();
			if (!isLatest()) return;
			requests = response.requests;
			auth.updateUser({ vacationBalance: response.vacationBalance });
			hasLoaded = true;
			cachedAt = Date.now();
		} catch (e) {
			if (!isLatest()) return;
			console.error('Failed to fetch requests and balance:', e);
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
		get usedDays() {
			return usedDays;
		},
		get upcomingDays() {
			return upcomingDays;
		},
		fetchRequests,
		createRequest,
		cancelRequest
	};
}

export const vacation = createVacationStore();
