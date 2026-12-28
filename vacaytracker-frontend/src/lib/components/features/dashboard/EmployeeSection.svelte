<script lang="ts">
	import { vacation } from '#lib/stores/vacation.svelte.js';
	import VacationBalanceCard from '#lib/components/features/dashboard/VacationBalanceCard.svelte';
	import RequestTabs from '#lib/components/features/vacation/RequestTabs.svelte';
	import TeamVacationList from '#lib/components/features/vacation/TeamVacationList.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import ListSkeleton from '#lib/components/ui/ListSkeleton.svelte';
	import LoadError from '#lib/components/ui/LoadError.svelte';
	import { Users } from 'lucide-svelte';
	import type { TeamVacation } from '#lib/types/index.js';

	interface Props {
		/** Null if they have not been loaded. */
		teamVacations?: TeamVacation[] | null;
		isLoadingTeam?: boolean;
		onRequestVacation?: () => void;
	}

	let { teamVacations = null, isLoadingTeam = false, onRequestVacation }: Props = $props();
</script>

<div class="space-y-6">
	{#if vacation.error}
		<LoadError
			message="Your balance and requests could not be loaded"
			onRetry={() => vacation.fetchRequests({ force: true })}
		/>
	{/if}

	<!-- Vacation Balance Card -->
	{#if vacation.balances.length > 0}
		<VacationBalanceCard
			balance={vacation.balances[0]}
			nextBalance={vacation.balances[1]}
			nextVacation={vacation.upcomingRequests[0] ?? null}
		/>
	{:else if vacation.isLoading}
		<Card>
			{#snippet header()}
				<h2 class="text-lg font-semibold text-ocean-700">Your Vacation Balance</h2>
			{/snippet}
			<ListSkeleton count={2} variant="simple" />
		</Card>
	{/if}

	<!-- Team Vacations This Month -->
	{#if teamVacations || isLoadingTeam}
		<Card>
			{#snippet header()}
				<div class="flex items-center justify-between">
					<h2 class="text-lg font-semibold text-ocean-700">Team Vacations This Month</h2>
					<Users class="w-5 h-5 text-ocean-400" />
				</div>
			{/snippet}

			<TeamVacationList vacations={teamVacations ?? []} isLoading={isLoadingTeam} />
		</Card>
	{/if}

	<!-- Your Requests (Tabbed) -->
	{#if vacation.isLoading}
		<Card>
			{#snippet header()}
				<div class="flex items-center justify-between">
					<h2 class="text-lg font-semibold text-ocean-700">Your Requests</h2>
				</div>
			{/snippet}
			<ListSkeleton count={3} variant="simple" />
		</Card>
	{:else if vacation.hasLoaded}
		<RequestTabs
			pendingRequests={vacation.pendingRequests}
			upcomingRequests={vacation.upcomingRequests}
			pastRequests={vacation.pastRequests}
			{onRequestVacation}
		/>
	{/if}
</div>
