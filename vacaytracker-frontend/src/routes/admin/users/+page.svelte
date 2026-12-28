<script lang="ts">
	import { onMount } from 'svelte';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { everyQuarterHour } from '#lib/stores/clock.svelte.js';
	import { toast } from '#lib/stores/toast.svelte.js';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Select from '#lib/components/ui/Select.svelte';
	import Pagination from '#lib/components/ui/Pagination.svelte';
	import UserTable from '#lib/components/features/admin/UserTable.svelte';
	import UserModal from '#lib/components/features/admin/UserModal.svelte';
	import PasswordModal from '#lib/components/features/admin/PasswordModal.svelte';
	import ConfirmDialog from '#lib/components/ui/ConfirmDialog.svelte';
	import LoadError from '#lib/components/ui/LoadError.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import { UserPlus, Search, Users } from 'lucide-svelte';
	import type { ManagedUser, Role } from '#lib/types/index.js';

	const roleFilterOptions = [
		{ value: 'all', label: 'All Roles' },
		{ value: 'admin', label: 'Admin' },
		{ value: 'employee', label: 'Employee' }
	];

	let searchQuery = $state('');
	let roleFilter = $state<'all' | Role>('all');
	let isUserModalOpen = $state(false);
	let editingUser = $state<ManagedUser | null>(null);
	let passwordUser = $state<ManagedUser | null>(null);
	let isPasswordOpen = $state(false);
	let deletingUser = $state<ManagedUser | null>(null);
	let isDeleteOpen = $state(false);
	let isDeleting = $state(false);

	// Load once on mount; searching is explicit (Enter or the Search button), not per keystroke
	onMount(() => {
		loadUsers();
		admin.fetchSettings(); // the company's default days, which the user form names
	});

	// A new vacation year may have begun
	everyQuarterHour(() => {
		admin.refreshUsers();
		admin.fetchSettings();
	});

	function loadUsers(page = 1) {
		admin.fetchUsers({
			page,
			limit: 10,
			search: searchQuery || undefined,
			role: roleFilter === 'all' ? undefined : roleFilter
		});
	}

	function handleSearch() {
		loadUsers(1);
	}

	function openCreateModal() {
		editingUser = null;
		isUserModalOpen = true;
	}

	function openEditModal(user: ManagedUser) {
		editingUser = user;
		isUserModalOpen = true;
	}

	function openPasswordModal(user: ManagedUser) {
		passwordUser = user;
		isPasswordOpen = true;
	}

	function openDeleteModal(user: ManagedUser) {
		deletingUser = user;
		isDeleteOpen = true;
	}

	async function handleDelete() {
		if (!deletingUser) return;

		isDeleting = true;
		try {
			await admin.deleteUser(deletingUser.id);
			toast.success('User deleted');
			isDeleteOpen = false;
		} catch (error) {
			toast.error(error instanceof Error ? error.message : 'Failed to delete user');
		} finally {
			isDeleting = false;
		}
	}
</script>

<svelte:head>
	<title>User Management - VacayTracker</title>
</svelte:head>

<div class="space-y-6">
	<div class="flex items-center justify-between">
		<div>
			<h1 class="text-2xl font-bold text-ocean-800">User Management</h1>
			<p class="text-ocean-600">Manage your team members</p>
		</div>
		<Button onclick={openCreateModal}>
			<UserPlus class="w-4 h-4 mr-2" />
			Add User
		</Button>
	</div>

	<Card>
		{#snippet header()}
			<div class="flex flex-col sm:flex-row gap-4">
				<div class="flex-1 relative">
					<Search class="absolute left-4 top-1/2 -translate-y-1/2 w-4 h-4 text-ocean-400" />
					<input
						type="search"
						aria-label="Search users"
						placeholder="Search users..."
						bind:value={searchQuery}
						onkeydown={(e) => e.key === 'Enter' && handleSearch()}
						class="w-full pl-11 pr-4 py-2.5 rounded-lg border-2 border-ocean-500/40 bg-white text-ocean-900 placeholder-ocean-500/50 transition-all duration-200 focus:outline-none focus:ring-2 focus:ring-ocean-500/30 focus:border-ocean-500 hover:border-ocean-500"
					/>
				</div>
				<div class="w-40">
					<Select
						bind:value={roleFilter}
						options={roleFilterOptions}
						aria-label="Filter by role"
						onchange={() => loadUsers(1)}
					/>
				</div>
				<Button variant="outline" onclick={handleSearch}>
					<Search class="w-4 h-4 mr-2" />
					Search
				</Button>
			</div>
		{/snippet}

		{#if admin.errors.users}
			<LoadError message="The users could not be loaded" onRetry={admin.refreshUsers} />
		{/if}

		{#if admin.isLoading}
			<div class="space-y-3 py-4">
				{#each [1, 2, 3, 4, 5] as n (n)}
					<div class="flex items-center gap-4 p-4 border border-sand-200 rounded-lg">
						<Skeleton variant="avatar" />
						<div class="flex-1 space-y-2">
							<Skeleton variant="text" width="30%" />
							<Skeleton variant="text" width="50%" />
						</div>
						<Skeleton variant="text" width="60px" />
						<Skeleton variant="text" width="80px" />
					</div>
				{/each}
			</div>
		{:else if admin.users.length === 0}
			{#if !admin.errors.users}
				<div class="py-8 text-center">
					<Users class="w-12 h-12 mx-auto text-ocean-300 mb-2" />
					<p class="text-ocean-500">No users found</p>
				</div>
			{/if}
		{:else}
			<UserTable
				users={admin.users}
				onEdit={openEditModal}
				onSetPassword={openPasswordModal}
				onDelete={openDeleteModal}
			/>

			{#if admin.pagination.totalPages > 1}
				<div class="mt-4 pt-4 border-t border-sand-200">
					<Pagination
						page={admin.pagination.page}
						totalPages={admin.pagination.totalPages}
						onPageChange={loadUsers}
					/>
				</div>
			{/if}
		{/if}

		{#snippet footer()}
			<p class="text-sm text-ocean-500">
				{#if admin.users.length > 0}
					Showing {admin.users.length} of {admin.pagination.total} users
				{/if}
			</p>
		{/snippet}
	</Card>
</div>

<UserModal
	bind:open={isUserModalOpen}
	user={editingUser}
	defaultVacationDays={admin.errors.settings ? undefined : admin.settings?.defaultVacationDays}
	vacationYear={admin.vacationYear}
	onClosed={() => (editingUser = null)}
/>

<PasswordModal
	bind:open={isPasswordOpen}
	user={passwordUser}
	onClosed={() => (passwordUser = null)}
/>

<ConfirmDialog
	bind:open={isDeleteOpen}
	title="Delete User"
	description="Are you sure you want to delete {deletingUser?.name}? This will remove all their data and cannot be undone."
	confirmText="Delete"
	isLoading={isDeleting}
	onConfirm={handleDelete}
	onClosed={() => (deletingUser = null)}
/>
