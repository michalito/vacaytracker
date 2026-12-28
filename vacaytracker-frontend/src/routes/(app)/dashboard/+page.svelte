<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { auth } from '#lib/stores/auth.svelte.js';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { vacation } from '#lib/stores/vacation.svelte.js';
	import { calendar } from '#lib/stores/calendar.svelte.js';
	import { clock } from '#lib/stores/clock.svelte.js';
	import { settingsApi, type PublicSettings } from '#lib/api/settings.js';
	import AdminSection from '#lib/components/features/dashboard/AdminSection.svelte';
	import EmployeeSection from '#lib/components/features/dashboard/EmployeeSection.svelte';
	import RequestModal from '#lib/components/features/vacation/RequestModal.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import LoadError from '#lib/components/ui/LoadError.svelte';
	import { Plus } from 'lucide-svelte';

	let isRequestModalOpen = $state(false);
	let isLoadingAdmin = $state(true);
	let publicSettings = $state<PublicSettings | null>(null);

	onMount(() => {
		vacation.fetchRequests();
		loadSettings();
		if (auth.isAdmin) loadAdmin();
	});

	// The team overview shows the current month, which can change while the page is open
	const currentMonth = $derived(clock.today.slice(0, 7));
	$effect(() => {
		if (currentMonth) untrack(() => calendar.fetchCurrentMonth());
	});

	const teamError = $derived(
		calendar.currentMonthError ??
			(auth.isAdmin ? (admin.errors.pendingRequests ?? admin.errors.users) : null)
	);

	// The request form previews business days with the company's weekend policy
	async function loadSettings() {
		try {
			publicSettings = await settingsApi.getPublic();
		} catch (e) {
			console.error('Failed to fetch settings:', e);
		}
	}

	async function loadAdmin() {
		await Promise.all([admin.fetchPendingRequests(), admin.fetchUsers({ limit: 1 })]);
		isLoadingAdmin = false;
	}

	// What did load is still cached, so this only repeats what failed
	function retryTeam() {
		calendar.fetchCurrentMonth();
		if (auth.isAdmin) loadAdmin();
	}
</script>

<svelte:head>
	<title>Dashboard - VacayTracker</title>
</svelte:head>

<div class="space-y-6">
	<!-- Welcome Header -->
	<div class="flex items-center justify-between">
		<div>
			<h1 class="text-2xl font-bold text-ocean-800">
				Welcome back, {auth.user?.name?.split(' ')[0]}!
			</h1>
			<p class="text-ocean-600">Here's your vacation overview</p>
		</div>
		<Button onclick={() => (isRequestModalOpen = true)}>
			<Plus class="w-4 h-4 mr-2" />
			Request Vacation
		</Button>
	</div>

	{#if teamError}
		<LoadError message="The team overview could not be loaded" onRetry={retryTeam} />
	{/if}

	<!-- Admin Section (only for admins) -->
	{#if auth.isAdmin}
		<AdminSection isLoading={isLoadingAdmin} teamVacations={calendar.currentMonthVacations} />
	{/if}

	<!-- Employee Section (for everyone) -->
	<EmployeeSection
		teamVacations={calendar.currentMonthVacations}
		isLoadingTeam={!calendar.currentMonthVacations && !calendar.currentMonthError}
		onRequestVacation={() => (isRequestModalOpen = true)}
	/>
</div>

<RequestModal bind:open={isRequestModalOpen} weekendPolicy={publicSettings?.weekendPolicy} />
