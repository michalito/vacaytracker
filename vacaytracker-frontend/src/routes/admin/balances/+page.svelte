<script lang="ts">
	import { admin } from '#lib/stores/admin.svelte.js';
	import { onNewDay } from '#lib/stores/clock.svelte.js';
	import { formatDateMedium } from '#lib/utils/date.js';
	import Card from '#lib/components/ui/Card.svelte';
	import BalanceEditor from '#lib/components/features/admin/BalanceEditor.svelte';
	import LoadError from '#lib/components/ui/LoadError.svelte';
	import Pagination from '#lib/components/ui/Pagination.svelte';
	import { Wallet, Users } from 'lucide-svelte';

	$effect(() => {
		admin.fetchUsers({ limit: 20 });
	});

	onNewDay(admin.refreshUsers); // a new vacation year may have begun

	function handlePageChange(page: number) {
		admin.fetchUsers({ page, limit: 20 });
	}

	// Everyone is listed here, at least the admin who is looking. No users: no figures yet.
	const hasFigures = $derived(admin.users.length > 0);
	const vacationYear = $derived(admin.users[0]?.balance);
</script>

<svelte:head>
	<title>Vacation Balances - VacayTracker</title>
</svelte:head>

<div class="space-y-6">
	<div>
		<h1 class="text-2xl font-bold text-ocean-800">Vacation Balances</h1>
		<p class="text-ocean-600">
			{#if vacationYear}
				Vacation year {formatDateMedium(vacationYear.from)} – {formatDateMedium(vacationYear.to)}
			{:else}
				Manage vacation days for your team
			{/if}
		</p>
	</div>

	<!-- Summary Stats -->
	<div class="grid grid-cols-1 md:grid-cols-3 gap-4">
		<div
			class="bg-white/80 backdrop-blur-sm rounded-xl shadow-md border border-white/40 p-5 transition-all duration-200 hover:shadow-lg"
		>
			<div class="flex items-center gap-4">
				<div class="p-3 rounded-xl bg-ocean-500/10 text-ocean-600">
					<Users class="w-6 h-6" />
				</div>
				<div>
					<p class="text-2xl font-bold text-ocean-900">
						{hasFigures ? admin.pagination.total : '–'}
					</p>
					<p class="text-sm text-ocean-500">Total Users</p>
				</div>
			</div>
		</div>

		<div
			class="bg-white/80 backdrop-blur-sm rounded-xl shadow-md border border-white/40 p-5 transition-all duration-200 hover:shadow-lg"
		>
			<div class="flex items-center gap-4">
				<div class="p-3 rounded-xl bg-ocean-400/10 text-ocean-500">
					<Wallet class="w-6 h-6" />
				</div>
				<div>
					<p class="text-2xl font-bold text-ocean-900">{hasFigures ? admin.totalBalance : '–'}</p>
					<p class="text-sm text-ocean-500">Total Days Left</p>
				</div>
			</div>
		</div>

		<div
			class="bg-white/80 backdrop-blur-sm rounded-xl shadow-md border border-white/40 p-5 transition-all duration-200 hover:shadow-lg"
		>
			<div class="flex items-center gap-4">
				<div class="p-3 rounded-xl bg-coral-400/10 text-coral-500">
					<Wallet class="w-6 h-6" />
				</div>
				<div>
					<p class="text-2xl font-bold text-ocean-900">
						{hasFigures ? Math.round(admin.totalBalance / admin.pagination.total) : '–'}
					</p>
					<p class="text-sm text-ocean-500">Average Days Left</p>
				</div>
			</div>
		</div>
	</div>

	<Card>
		{#snippet header()}
			<div class="flex items-center gap-2">
				<Wallet class="w-5 h-5 text-ocean-500" />
				<h2 class="text-lg font-semibold text-ocean-700">User Balances</h2>
			</div>
			<p class="mt-1 text-sm text-ocean-500">
				Pending requests are not deducted yet. A correction only counts for this vacation year.
			</p>
		{/snippet}

		{#if admin.errors.users}
			<LoadError message="The balances could not be loaded" onRetry={admin.refreshUsers} />
		{/if}

		{#if admin.isLoading}
			<div class="py-8 text-center text-ocean-500">Loading balances...</div>
		{:else if admin.users.length === 0}
			{#if !admin.errors.users}
				<div class="py-8 text-center">
					<Users class="w-12 h-12 mx-auto text-ocean-300 mb-2" />
					<p class="text-ocean-500">No users found</p>
				</div>
			{/if}
		{:else}
			<div class="divide-y divide-sand-100">
				{#each admin.users as user (user.id)}
					<BalanceEditor {user} />
				{/each}
			</div>

			{#if admin.pagination.totalPages > 1}
				<div class="mt-4 pt-4 border-t border-sand-200">
					<Pagination
						page={admin.pagination.page}
						totalPages={admin.pagination.totalPages}
						onPageChange={handlePageChange}
					/>
				</div>
			{/if}
		{/if}
	</Card>
</div>
