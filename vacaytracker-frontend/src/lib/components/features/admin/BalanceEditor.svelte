<script lang="ts">
	import type { ManagedUser } from '#lib/types/index.js';
	import { getChangedBalance } from '#lib/api/client.js';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { toast } from '#lib/stores/toast.svelte.js';
	import { INVALID_DAYS_MESSAGE, isValidDays, MAX_DAYS } from '#lib/utils/limits.js';
	import Avatar from '#lib/components/ui/Avatar.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import { Check, X, Edit2 } from 'lucide-svelte';

	interface Props {
		user: ManagedUser;
	}

	let { user }: Props = $props();

	let isEditing = $state(false);
	let editValue = $state<number | null | undefined>();
	let isSaving = $state(false);

	// The days left that the correction is based on; the server refuses to replace another number
	let baseValue = 0;

	function load(daysLeft: number) {
		baseValue = daysLeft;
		editValue = daysLeft;
	}

	function startEdit() {
		load(user.balance.left);
		isEditing = true;
	}

	function cancelEdit() {
		isEditing = false;
	}

	async function saveEdit() {
		if (isSaving) return;
		if (editValue === baseValue) {
			isEditing = false;
			return;
		}
		if (!isValidDays(editValue)) {
			toast.error('Balance not saved', INVALID_DAYS_MESSAGE);
			return;
		}

		isSaving = true;
		try {
			await admin.setDaysLeft(user.id, editValue, baseValue);
			toast.success(`Updated balance for ${user.name}`);
			isEditing = false;
		} catch (error) {
			// Start over from the current balance. Keeping the number would let a double click or a
			// held Enter key replace a balance the admin has not seen yet.
			const changedBalance = getChangedBalance(error);
			if (changedBalance !== undefined) load(changedBalance);
			toast.error('Failed to update balance', error instanceof Error ? error.message : undefined);
		} finally {
			isSaving = false;
		}
	}

	function handleKeyDown(e: KeyboardEvent) {
		if (e.key === 'Enter') {
			saveEdit();
		} else if (e.key === 'Escape' && !isSaving) {
			cancelEdit();
		}
	}
</script>

<div
	class="flex flex-wrap items-center justify-between gap-y-2 py-3 px-4 hover:bg-sand-50 rounded-lg transition-colors"
>
	<div class="flex items-center gap-3">
		<Avatar name={user.name} size="sm" />
		<div>
			<p class="font-medium text-ocean-800">{user.name}</p>
			<p class="text-sm text-ocean-500">{user.email}</p>
		</div>
	</div>

	<div class="ml-auto flex items-center gap-2">
		{#if isEditing}
			<input
				type="number"
				bind:value={editValue}
				onkeydown={handleKeyDown}
				min="0"
				max={MAX_DAYS}
				step="1"
				aria-invalid={isValidDays(editValue) ? undefined : 'true'}
				aria-label={`Days left for ${user.name}`}
				class="w-20 px-2 py-1 text-center rounded-lg border-2 border-ocean-500/40 bg-white text-ocean-900 transition-all duration-200 focus:outline-none focus:ring-2 focus:ring-ocean-500/30 focus:border-ocean-500"
			/>
			<Button
				variant="ghost"
				size="sm"
				onclick={saveEdit}
				loading={isSaving}
				aria-label={`Save balance for ${user.name}`}
				title={`Save balance for ${user.name}`}
			>
				<Check class="w-4 h-4 text-green-600" />
			</Button>
			<Button
				variant="ghost"
				size="sm"
				onclick={cancelEdit}
				disabled={isSaving}
				aria-label={`Cancel editing balance for ${user.name}`}
				title={`Cancel editing balance for ${user.name}`}
			>
				<X class="w-4 h-4 text-error" />
			</Button>
		{:else}
			<span class={['font-bold', user.balance.left < 0 ? 'text-error' : 'text-ocean-800']}>
				{user.balance.left}
			</span>
			<span class="text-ocean-500 text-sm">of {user.balance.total} days left</span>
			<Button
				variant="ghost"
				size="sm"
				onclick={startEdit}
				aria-label={`Edit balance for ${user.name}`}
				title={`Edit balance for ${user.name}`}
			>
				<Edit2 class="w-4 h-4" />
			</Button>
		{/if}
	</div>
</div>
