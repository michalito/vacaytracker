<script lang="ts">
	import { untrack } from 'svelte';
	import type { User } from '#lib/types/index.js';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { toast } from '#lib/stores/toast.svelte.js';
	import { getPasswordError } from '#lib/utils/limits.js';
	import Modal from '#lib/components/ui/Modal.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import { KeyRound } from 'lucide-svelte';

	interface Props {
		open: boolean;
		/** Who gets the new password */
		user: User | null;
		/** Runs once the modal has fully closed, however it was closed. */
		onClosed?: () => void;
	}

	let { open = $bindable(false), user, onClosed }: Props = $props();

	let password = $state('');
	let error = $state<string | undefined>();
	let isSubmitting = $state(false);

	$effect.pre(() => {
		if (open) untrack(reset);
	});

	function reset() {
		password = '';
		error = undefined;
	}

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		if (!user) return;
		error = getPasswordError(password);
		if (error) return;

		isSubmitting = true;
		try {
			await admin.setPassword(user.id, password);
			toast.success(`${user.name} has a new password`);
			open = false;
		} catch (e) {
			toast.error('Failed to set the password', e instanceof Error ? e.message : undefined);
		} finally {
			isSubmitting = false;
		}
	}
</script>

<Modal bind:open title="Set New Password" icon={KeyRound} {isSubmitting} {onClosed}>
	{#snippet description()}
		For <strong>{user?.name}</strong>, who is then signed out on all devices.
	{/snippet}

	<form onsubmit={handleSubmit} class="space-y-4 p-4" novalidate>
		<Input
			type="password"
			label="New Password"
			placeholder="At least 8 characters"
			bind:value={password}
			{error}
			autocomplete="new-password"
			showPasswordToggle
			required
		/>
		<p class="text-sm text-ocean-600">
			They get it by email if VacayTracker is set up to send emails. Otherwise, tell them yourself.
			They should change it after signing in.
		</p>

		<div class="flex gap-3 pt-2">
			<Button
				type="button"
				variant="outline"
				class="flex-1"
				onclick={() => (open = false)}
				disabled={isSubmitting}
			>
				Cancel
			</Button>
			<Button type="submit" variant="primary" class="flex-1" loading={isSubmitting}>
				Set Password
			</Button>
		</div>
	</form>
</Modal>
