<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { auth } from '#lib/stores/auth.svelte.js';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { vacation } from '#lib/stores/vacation.svelte.js';
	import { calendar } from '#lib/stores/calendar.svelte.js';
	import { clock } from '#lib/stores/clock.svelte.js';
	import { settingsApi, type PublicSettings } from '#lib/api/settings.js';
	import { toast } from '#lib/stores/toast.svelte.js';
	import AdminSection from '#lib/components/features/dashboard/AdminSection.svelte';
	import EmployeeSection from '#lib/components/features/dashboard/EmployeeSection.svelte';
	import RequestModal from '#lib/components/features/vacation/RequestModal.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import { Plus } from 'lucide-svelte';

	let isRequestModalOpen = $state(false);
	let isLoadingTeam = $state(true);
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
		if (currentMonth) untrack(loadTeam);
	});

	// The request form previews business days with the company's weekend policy
	async function loadSettings() {
		try {
			publicSettings = await settingsApi.getPublic();
		} catch (e) {
			console.error('Failed to fetch settings:', e);
		}
	}

	async function loadTeam() {
		try {
			await calendar.fetchCurrentMonth();
		} catch (e) {
			toast.error('Failed to load team vacations', e instanceof Error ? e.message : undefined);
		} finally {
			isLoadingTeam = false;
		}
	}

	async function loadAdmin() {
		await Promise.all([admin.fetchPendingRequests(), admin.fetchUsers({ limit: 1 })]);
		isLoadingAdmin = false;
		const failure = admin.errors.pendingRequests ?? admin.errors.users;
		if (failure) toast.error('Failed to load the admin overview', failure);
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

	<!-- Admin Section (only for admins) -->
	{#if auth.isAdmin}
		<AdminSection isLoading={isLoadingAdmin} teamVacations={calendar.currentMonthVacations} />
	{/if}

	<!-- Employee Section (for everyone) -->
	<EmployeeSection
		teamVacations={calendar.currentMonthVacations}
		{isLoadingTeam}
		onRequestVacation={() => (isRequestModalOpen = true)}
	/>
</div>

<RequestModal bind:open={isRequestModalOpen} weekendPolicy={publicSettings?.weekendPolicy} />
