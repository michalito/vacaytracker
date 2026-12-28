<script lang="ts">
	import { untrack } from 'svelte';
	import { isStateConflict } from '#lib/api/client.js';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { toast } from '#lib/stores/toast.svelte.js';
	import { changesBetween, withChanges } from '#lib/utils/changes.js';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Select from '#lib/components/ui/Select.svelte';
	import ConfirmDialog from '#lib/components/ui/ConfirmDialog.svelte';
	import ListSkeleton from '#lib/components/ui/ListSkeleton.svelte';
	import LockableFields from '#lib/components/ui/LockableFields.svelte';
	import LoadError from '#lib/components/ui/LoadError.svelte';
	import WeekendPolicy from '#lib/components/features/admin/WeekendPolicy.svelte';
	import NewsletterSettings from '#lib/components/features/admin/NewsletterSettings.svelte';
	import EmailTestPanel from '#lib/components/features/admin/EmailTestPanel.svelte';
	import { Settings, Save, RotateCcw } from 'lucide-svelte';
	import type { Settings as SavedSettings, SettingsForm } from '#lib/types/index.js';

	// What the form shows, and the saved settings it is compared with. Null until they are loaded:
	// made-up values in their place could be saved by mistake.
	let draft = $state<SettingsForm | null>(null);
	let saved = $state.raw<SettingsForm | null>(null);
	const changes = $derived(draft && saved ? changesBetween(saved, $state.snapshot(draft)) : {});
	const hasChanges = $derived(Object.keys(changes).length > 0);

	let isSaving = $state(false);
	let isResetting = $state(false);
	let resetDialogOpen = $state(false);
	// The number of days that the reset dialog names. It stays the same while the dialog is open,
	// even if the settings are loaded again, so the admin confirms what they have read.
	let resetDays = $state(0);

	function editable(settings: SavedSettings): SettingsForm {
		const { enabled, frequency, dayOfMonth } = settings.newsletter;
		return $state.snapshot({
			defaultVacationDays: settings.defaultVacationDays,
			vacationResetMonth: settings.vacationResetMonth,
			weekendPolicy: settings.weekendPolicy,
			newsletter: { enabled, frequency, dayOfMonth }
		});
	}

	$effect(() => {
		admin.fetchSettings();
	});

	// The settings are also loaded again while someone edits them, for example after a newsletter
	// was sent. That must neither undo their edits nor hide what another admin has changed.
	$effect.pre(() => {
		const latest = admin.settings && editable(admin.settings);
		untrack(() => {
			draft = latest && withChanges(latest, changes);
			saved = latest;
		});
	});

	async function saveSettings(event: SubmitEvent) {
		event.preventDefault();
		isSaving = true;
		try {
			await admin.updateSettings(changes);
			toast.success('Settings saved');
		} catch (error) {
			toast.error('Failed to save settings', error instanceof Error ? error.message : undefined);
		} finally {
			isSaving = false;
		}
	}

	function openResetDialog() {
		if (!saved) return;
		resetDays = saved.defaultVacationDays;
		resetDialogOpen = true;
	}

	async function resetAllBalances() {
		isResetting = true;
		try {
			const result = await admin.resetAllBalances(resetDays);
			toast.success(`Reset ${result.usersUpdated} employee balances to ${result.newBalance} days`);
			resetDialogOpen = false;
		} catch (error) {
			// Another admin has changed the default. The new one needs a new confirmation.
			if (isStateConflict(error)) resetDialogOpen = false;
			toast.error('Failed to reset balances', error instanceof Error ? error.message : undefined);
		} finally {
			isResetting = false;
		}
	}

	const months = [
		{ value: '1', label: 'January' },
		{ value: '2', label: 'February' },
		{ value: '3', label: 'March' },
		{ value: '4', label: 'April' },
		{ value: '5', label: 'May' },
		{ value: '6', label: 'June' },
		{ value: '7', label: 'July' },
		{ value: '8', label: 'August' },
		{ value: '9', label: 'September' },
		{ value: '10', label: 'October' },
		{ value: '11', label: 'November' },
		{ value: '12', label: 'December' }
	];
</script>

<svelte:head>
	<title>Settings - VacayTracker</title>
</svelte:head>

<div class="space-y-6">
	<div class="flex items-center justify-between">
		<div>
			<h1 class="text-2xl font-bold text-ocean-800">Settings</h1>
			<p class="text-ocean-600">Configure your VacayTracker instance</p>
		</div>
		<Button type="submit" form="settings" loading={isSaving} disabled={!hasChanges}>
			<Save class="w-4 h-4 mr-2" />
			Save Changes
		</Button>
	</div>

	{#if admin.errors.settings}
		<LoadError
			message="The settings could not be loaded"
			hint={saved ? undefined : 'You can change them once they are.'}
			onRetry={() => admin.fetchSettings({ force: true })}
		/>
	{/if}

	{#if draft && saved}
		<form id="settings" onsubmit={saveSettings}>
			<LockableFields class="space-y-6" locked={isSaving}>
				<!-- General Settings -->
				<Card>
					{#snippet header()}
						<div class="flex items-center gap-2">
							<Settings class="w-5 h-5 text-ocean-500" />
							<h2 class="text-lg font-semibold text-ocean-700">General Settings</h2>
						</div>
					{/snippet}

					<div class="space-y-4">
						<div>
							<label
								for="defaultVacationDays"
								class="block text-sm font-semibold text-ocean-800 mb-1.5"
							>
								Default Vacation Days
							</label>
							<input
								id="defaultVacationDays"
								type="number"
								bind:value={draft.defaultVacationDays}
								required
								min="0"
								max="365"
								class="w-full max-w-xs px-4 py-2.5 rounded-lg border-2 border-ocean-500/40 bg-white text-ocean-900 transition-all duration-200 focus:outline-none focus:ring-2 focus:ring-ocean-500/30 focus:border-ocean-500 hover:border-ocean-500"
							/>
							<p class="text-xs text-ocean-500 mt-1.5">
								Number of vacation days new employees receive by default.
							</p>
						</div>

						<div class="max-w-xs">
							<Select
								label="Vacation Reset Month"
								bind:value={
									() => String(draft?.vacationResetMonth),
									(month) => draft && (draft.vacationResetMonth = Number(month))
								}
								options={months}
							/>
							<p class="text-xs text-ocean-500 mt-1.5">
								A note of when to reset the balances. It does not happen by itself: use the button
								below.
							</p>
						</div>
					</div>
				</Card>

				<WeekendPolicy bind:policy={draft.weekendPolicy} />

				<NewsletterSettings bind:config={draft.newsletter} />
			</LockableFields>
		</form>

		<!-- Year-End Reset -->
		<Card>
			{#snippet header()}
				<div class="flex items-center gap-2">
					<RotateCcw class="w-5 h-5 text-ocean-500" />
					<h2 class="text-lg font-semibold text-ocean-700">Year-End Balance Reset</h2>
				</div>
			{/snippet}

			<div class="space-y-4">
				<p class="text-sm text-ocean-600">
					Reset all employee vacation balances to the saved default ({saved.defaultVacationDays} days).
					This is typically done at the start of a new year.
				</p>
				<Button variant="outline" onclick={openResetDialog}>
					<RotateCcw class="w-4 h-4 mr-2" />
					Reset All Balances
				</Button>
			</div>
		</Card>
	{:else if !admin.errors.settings}
		<ListSkeleton count={3} />
	{/if}

	<EmailTestPanel />
</div>

<!-- Reset Confirmation Dialog. The server resets to the saved default, not to an unsaved edit. -->
<ConfirmDialog
	bind:open={resetDialogOpen}
	title="Reset All Balances"
	confirmText="Reset Balances"
	variant="warning"
	isLoading={isResetting}
	onConfirm={resetAllBalances}
>
	{#snippet description()}
		This will reset vacation balances for <strong>all employees</strong> to
		<strong>{resetDays} days</strong>. This action cannot be undone.
	{/snippet}
</ConfirmDialog>
