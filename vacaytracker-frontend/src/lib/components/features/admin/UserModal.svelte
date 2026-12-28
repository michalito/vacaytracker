<script lang="ts">
	import { untrack } from 'svelte';
	import type { User, Role } from '#lib/types/index.js';
	import { getChangedBalance } from '#lib/api/client.js';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { toast } from '#lib/stores/toast.svelte.js';
	import {
		getPasswordError,
		INVALID_BALANCE_MESSAGE,
		isValidBalance,
		MAX_VACATION_BALANCE
	} from '#lib/utils/limits.js';
	import { changesBetween } from '#lib/utils/changes.js';
	import Modal from '#lib/components/ui/Modal.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import Select from '#lib/components/ui/Select.svelte';
	import { UserPlus, Edit } from 'lucide-svelte';

	const roleOptions = [
		{ value: 'employee', label: 'Employee' },
		{ value: 'admin', label: 'Admin' }
	];

	interface Props {
		open: boolean;
		/** User to edit; `null` creates a new user. */
		user?: User | null;
		/** Balance pre-filled for new users (the company default), once it is known. */
		defaultVacationDays?: number;
		/** Runs once the modal has fully closed, however it was closed. */
		onClosed?: () => void;
	}

	let { open = $bindable(false), user = null, defaultVacationDays, onClosed }: Props = $props();

	let name = $state('');
	let email = $state('');
	let password = $state('');
	let role = $state<Role>('employee');
	// Number inputs bind an empty field as null/undefined
	let vacationBalance = $state<number | null | undefined>();
	let startDate = $state('');
	let isSubmitting = $state(false);
	let errors = $state<Record<string, string>>({});

	const isEditing = $derived(!!user);

	// The profile the form was loaded with (not reactive on purpose)
	let loaded = { name: '', email: '', role: 'employee' as Role, startDate: '' };
	// Whether the admin has typed a balance since the form was loaded (not reactive on purpose)
	let balanceEdited = false;
	// The balance an edit is based on; the server refuses to replace another one
	let baseBalance = 0;

	// Load the form every time the modal opens, so a cancelled edit never leaks into the next one
	$effect.pre(() => {
		if (!open) return;
		const current = user;
		untrack(() => loadForm(current));
	});

	// Company settings load asynchronously: if the default arrives after the create form opened,
	// adopt it unless the admin already entered a balance
	$effect.pre(() => {
		const companyDefault = defaultVacationDays;
		if (open && !user && !balanceEdited) vacationBalance = companyDefault;
	});

	function loadForm(current: User | null) {
		name = current?.name ?? '';
		email = current?.email ?? '';
		password = '';
		role = current?.role ?? 'employee';
		vacationBalance = current?.vacationBalance ?? defaultVacationDays;
		balanceEdited = false;
		baseBalance = vacationBalance ?? 0;
		startDate = current?.startDate ?? '';
		loaded = { name: name.trim(), email: email.trim(), role, startDate };
		errors = {};
	}

	function validate(form: HTMLFormElement): boolean {
		const next: Record<string, string> = {};

		if (!name.trim()) {
			next.name = 'Name is required';
		}

		if (!email.trim()) {
			next.email = 'Email is required';
		} else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) {
			next.email = 'Invalid email format';
		}

		if (!isEditing) {
			const passwordError = password
				? getPasswordError(password)
				: 'Password is required for new users';
			if (passwordError) next.password = passwordError;
		}

		// Without a balance, the server gives a new user the company default
		const usesDefault = !user && !balanceEdited && defaultVacationDays === undefined;
		if (!usesDefault && !isValidBalance(vacationBalance)) {
			next.vacationBalance = INVALID_BALANCE_MESSAGE;
		}

		// An incomplete date looks like an empty one
		if (form.querySelector<HTMLInputElement>('input[type="date"]')?.validity.badInput) {
			next.startDate = 'Enter a complete date or clear the field';
		}

		errors = next;
		return Object.keys(next).length === 0;
	}

	async function handleSubmit(e: SubmitEvent & { currentTarget: HTMLFormElement }) {
		e.preventDefault();
		if (!validate(e.currentTarget)) return;

		isSubmitting = true;
		try {
			if (user) {
				const balance = vacationBalance ?? 0;
				const profile = { name: name.trim(), email: email.trim(), role, startDate };
				await admin.updateUser(user.id, {
					...changesBetween(loaded, profile),
					...(balance !== baseBalance && {
						vacationBalance: balance,
						expectedBalance: baseBalance
					})
				});
				toast.success('User updated');
			} else {
				await admin.createUser({
					name: name.trim(),
					email: email.trim(),
					password,
					role,
					vacationBalance: vacationBalance ?? undefined,
					startDate: startDate || undefined
				});
				toast.success('User created');
			}
			open = false;
		} catch (error) {
			const message = error instanceof Error ? error.message : 'Failed to save user';
			const changedBalance = getChangedBalance(error);
			if (changedBalance !== undefined) {
				// Start over from the current balance. Keeping the number would let a double click or
				// a held Enter key replace a balance the admin has not seen yet.
				vacationBalance = baseBalance = changedBalance;
				errors = { vacationBalance: message };
			}
			toast.error(message);
		} finally {
			isSubmitting = false;
		}
	}
</script>

<Modal
	bind:open
	title={isEditing ? 'Edit User' : 'Create User'}
	icon={isEditing ? Edit : UserPlus}
	closeLabel="Close user form"
	{isSubmitting}
	{onClosed}
>
	<form onsubmit={handleSubmit} class="space-y-4 p-4" novalidate>
		<Input label="Name" placeholder="John Doe" bind:value={name} error={errors.name} required />

		<Input
			type="email"
			label="Email"
			placeholder="john@company.com"
			bind:value={email}
			error={errors.email}
			required
		/>

		{#if !isEditing}
			<Input
				type="password"
				label="Password"
				placeholder="Enter password"
				bind:value={password}
				error={errors.password}
				autocomplete="new-password"
				showPasswordToggle
				required
			/>
		{/if}

		<Select label="Role" bind:value={role} options={roleOptions} />

		<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
			<div>
				<label
					for="user-vacation-balance"
					class="mb-1.5 block text-sm font-semibold text-ocean-800"
				>
					Vacation Balance
				</label>
				<input
					id="user-vacation-balance"
					type="number"
					bind:value={vacationBalance}
					placeholder="Company default"
					oninput={() => (balanceEdited = true)}
					min="0"
					max={MAX_VACATION_BALANCE}
					step="1"
					aria-invalid={errors.vacationBalance ? 'true' : undefined}
					aria-describedby={errors.vacationBalance ? 'user-vacation-balance-error' : undefined}
					class="w-full rounded-lg border-2 bg-white px-4 py-2.5 text-ocean-900 transition-all duration-200
						hover:border-ocean-500 focus:border-ocean-500 focus:outline-none focus:ring-2 focus:ring-ocean-500/30
						{errors.vacationBalance ? 'border-error' : 'border-ocean-500/40'}"
				/>
				{#if errors.vacationBalance}
					<p id="user-vacation-balance-error" class="mt-1.5 text-sm text-error">
						{errors.vacationBalance}
					</p>
				{/if}
			</div>
			<Input type="date" label="Start Date" bind:value={startDate} error={errors.startDate} />
		</div>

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
				{isEditing ? 'Save Changes' : 'Create User'}
			</Button>
		</div>
	</form>
</Modal>
