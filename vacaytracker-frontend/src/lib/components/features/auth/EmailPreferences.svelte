<script lang="ts">
	import { auth } from '#lib/stores/auth.svelte.js';
	import { authApi } from '#lib/api/auth.js';
	import { toast } from '#lib/stores/toast.svelte.js';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Checkbox from '#lib/components/ui/Checkbox.svelte';
	import { Mail } from 'lucide-svelte';

	// Only the initial values come from the store: `auth.user` also changes when the balance is
	// refreshed, which must not undo an unsaved choice
	let vacationUpdates = $state(auth.user?.emailPreferences?.vacationUpdates ?? true);
	let weeklyDigest = $state(auth.user?.emailPreferences?.weeklyDigest ?? false);
	let teamNotifications = $state(auth.user?.emailPreferences?.teamNotifications ?? true);
	let isSubmitting = $state(false);

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		isSubmitting = true;

		try {
			const result = await authApi.updateEmailPreferences({
				vacationUpdates,
				weeklyDigest,
				...(auth.isAdmin && { teamNotifications })
			});

			// Update local auth store
			auth.updateUser({
				emailPreferences: result.emailPreferences
			});

			toast.success('Email preferences updated');
		} catch (error) {
			toast.error(error instanceof Error ? error.message : 'Failed to update preferences');
		} finally {
			isSubmitting = false;
		}
	}
</script>

<Card>
	{#snippet header()}
		<div class="flex items-center gap-2">
			<Mail class="w-5 h-5 text-ocean-500" />
			<h2 class="text-lg font-semibold text-ocean-700">Email Preferences</h2>
		</div>
	{/snippet}

	<form onsubmit={handleSubmit} class="space-y-4">
		<p class="text-sm text-ocean-600 mb-4">
			Choose which email notifications you'd like to receive.
		</p>

		<label class="flex items-center gap-3 cursor-pointer">
			<Checkbox bind:checked={vacationUpdates} />
			<div>
				<p class="font-medium text-ocean-800">Vacation Updates</p>
				<p class="text-sm text-ocean-500">
					Receive notifications when your requests are approved or rejected
				</p>
			</div>
		</label>

		<label class="flex items-center gap-3 cursor-pointer">
			<Checkbox bind:checked={weeklyDigest} />
			<div>
				<p class="font-medium text-ocean-800">Newsletter</p>
				<p class="text-sm text-ocean-500">
					Get a summary of the team's vacations, every week or every month
				</p>
			</div>
		</label>

		{#if auth.isAdmin}
			<label class="flex items-center gap-3 cursor-pointer">
				<Checkbox bind:checked={teamNotifications} />
				<div>
					<p class="font-medium text-ocean-800">Requests to Review</p>
					<p class="text-sm text-ocean-500">Be notified when somebody requests vacation</p>
				</div>
			</label>
		{/if}

		<div class="pt-2">
			<Button type="submit" variant="primary" loading={isSubmitting}>Save Preferences</Button>
		</div>
	</form>
</Card>
