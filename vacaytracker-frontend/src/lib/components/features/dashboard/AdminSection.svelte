<script lang="ts">
	import { admin } from '#lib/stores/admin.svelte.js';
	import { clock } from '#lib/stores/clock.svelte.js';
	import Card from '#lib/components/ui/Card.svelte';
	import StatsCard from '#lib/components/ui/StatsCard.svelte';
	import StatsCardSkeleton from '#lib/components/ui/StatsCardSkeleton.svelte';
	import ListSkeleton from '#lib/components/ui/ListSkeleton.svelte';
	import PendingRequests from '#lib/components/features/admin/PendingRequests.svelte';
	import { Users, Umbrella, CalendarDays } from 'lucide-svelte';
	import type { TeamVacation } from '#lib/types/index.js';
	import { addDays, formatDateISO, isOngoing, parseISODate } from '#lib/utils/date.js';

	interface Props {
		isLoading?: boolean;
		/** At least those of the next seven days; null if they have not been loaded. */
		teamVacations?: TeamVacation[] | null;
	}

	let { isLoading = false, teamVacations = null }: Props = $props();

	const today = $derived(clock.today);

	const onLeaveToday = $derived(teamVacations?.filter((v) => isOngoing(v, today)).length);

	const upcomingThisWeek = $derived.by(() => {
		const weekFromNow = formatDateISO(addDays(parseISODate(today), 7));
		return teamVacations?.filter((v) => v.startDate > today && v.startDate <= weekFromNow).length;
	});
</script>

<div class="space-y-6">
	<!-- Stats Grid -->
	<div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
		{#if isLoading}
			<StatsCardSkeleton count={3} />
		{:else}
			<div class="contents content-fade-in">
				<!-- The list has at least the signed-in admin, unless it could not be loaded -->
				<StatsCard
					title="Total Crew"
					value={admin.users.length > 0 ? admin.pagination.total : '–'}
					icon={Users}
					color="ocean"
				/>
				<StatsCard
					title="On Leave Today"
					value={onLeaveToday ?? '–'}
					icon={Umbrella}
					color="coral"
				/>
				<StatsCard
					title="Upcoming This Week"
					value={upcomingThisWeek ?? '–'}
					icon={CalendarDays}
					color="ocean"
				/>
			</div>
		{/if}
	</div>

	<!-- Pending Requests (only shown when there are requests or loading) -->
	{#if isLoading || admin.pendingRequests.length > 0}
		<Card>
			{#snippet header()}
				<h2 class="text-lg font-semibold text-ocean-700">
					Pending Requests ({admin.pendingRequests.length})
				</h2>
			{/snippet}

			{#if isLoading}
				<ListSkeleton count={3} variant="withActions" />
			{:else}
				<div class="content-fade-in">
					<PendingRequests />
				</div>
			{/if}
		</Card>
	{/if}
</div>
