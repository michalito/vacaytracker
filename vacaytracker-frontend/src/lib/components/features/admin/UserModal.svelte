<script lang="ts">
	import { untrack } from 'svelte';
	import type { ManagedUser, Role, VacationYear } from '#lib/types/index.js';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { toast } from '#lib/stores/toast.svelte.js';
	import {
		getPasswordError,
		INVALID_DAYS_MESSAGE,
		isValidDays,
		MAX_DAYS
	} from '#lib/utils/limits.js';
	import { changesBetween } from '#lib/utils/changes.js';
	import { formatDateMedium } from '#lib/utils/date.js';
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
		user?: ManagedUser | null;
		/** What users without yearly days of their own get, once it is known. */
		defaultVacationDays?: number;
		/** The current one, once it is known */
		vacationYear?: VacationYear | null;
		/** Runs once the modal has fully closed, however it was closed. */
		onClosed?: () => void;
	}

	let {
		open = $bindable(false),
		user = null,
		defaultVacationDays,
		vacationYear = null,
		onClosed
	}: Props = $props();

	let name = $state('');
	let email = $state('');
	let password = $state('');
	let role = $state<Role>('employee');
	// Number inputs bind an empty field as null/undefined. Both may be empty: the user then gets the
	// company's default, and all of the yearly days.
	const days = $state<Record<'yearly' | 'left', number | null | undefined>>({
		yearly: null,
		left: null
	});
	// The first day of the vacation year that was shown when the days left were entered
	let daysLeftFrom: string | undefined;
	let startDate = $state('');
	let isSubmitting = $state(false);
	let errors = $state<Record<string, string>>({});

	const isEditing = $derived(!!user);

	// The profile the form was loaded with (not reactive on purpose)
	let loaded = profile();

	// Load the form every time the modal opens, so a cancelled edit never leaks into the next one
	$effect.pre(() => {
		if (!open) return;
		const current = user;
		untrack(() => loadForm(current));
	});

	function profile() {
		return {
			name: name.trim(),
			email: email.trim(),
			role,
			yearlyDays: days.yearly ?? null,
			startDate
		};
	}

	function loadForm(current: ManagedUser | null) {
		name = current?.name ?? '';
		email = current?.email ?? '';
		password = '';
		role = current?.role ?? 'employee';
		days.yearly = current?.yearlyDays ?? null;
		days.left = null;
		startDate = current?.startDate ?? '';
		loaded = profile();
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

		// Something that is not a number, or an incomplete date, looks like an empty field
		const isUnreadable = (selector: string) =>
			form.querySelector<HTMLInputElement>(selector)?.validity.badInput;
		for (const field of ['yearly', 'left'] as const) {
			const isEmpty = (days[field] ?? null) === null;
			if (isEmpty ? isUnreadable(`#user-days-${field}`) : !isValidDays(days[field])) {
				next[field] = INVALID_DAYS_MESSAGE;
			}
		}
		if (vacationYear && !next.left && days.left != null && daysLeftFrom !== vacationYear.from) {
			next.left = `The vacation year has changed. Enter the days left until ${formatDateMedium(vacationYear.to)}`;
		}
		if (isUnreadable('input[type="date"]')) {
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
				await admin.updateUser(user.id, changesBetween(loaded, profile()));
				toast.success('User updated');
			} else {
				await admin.createUser({
					name: name.trim(),
					email: email.trim(),
					password,
					role,
					yearlyDays: days.yearly ?? undefined,
					daysLeft: days.left ?? undefined,
					expectedFrom: days.left == null ? undefined : daysLeftFrom,
					startDate: startDate || undefined
				});
				toast.success('User created');
			}
			open = false;
		} catch (error) {
			toast.error(error instanceof Error ? error.message : 'Failed to save user');
		} finally {
			isSubmitting = false;
		}
	}
</script>

{#snippet daysField(field: 'yearly' | 'left', label: string, placeholder: string)}
	<div>
		<label for="user-days-{field}" class="mb-1.5 block text-sm font-semibold text-ocean-800">
			{label}
		</label>
		<input
			id="user-days-{field}"
			type="number"
			bind:value={days[field]}
			oninput={() => {
				if (field === 'left') daysLeftFrom = vacationYear?.from;
			}}
			{placeholder}
			min="0"
			max={MAX_DAYS}
			step="1"
			aria-invalid={errors[field] ? 'true' : undefined}
			aria-describedby={errors[field] ? `user-days-${field}-error` : undefined}
			class="w-full rounded-lg border-2 bg-white px-4 py-2.5 text-ocean-900 transition-all duration-200
				hover:border-ocean-500 focus:border-ocean-500 focus:outline-none focus:ring-2 focus:ring-ocean-500/30
				{errors[field] ? 'border-error' : 'border-ocean-500/40'}"
		/>
		{#if errors[field]}
			<p id="user-days-{field}-error" class="mt-1.5 text-sm text-error">{errors[field]}</p>
		{/if}
	</div>
{/snippet}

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
			{@render daysField(
				'yearly',
				'Vacation Days per Year',
				defaultVacationDays === undefined
					? 'Company default'
					: `Company default (${defaultVacationDays})`
			)}
			{#if !isEditing && vacationYear}
				{@render daysField(
					'left',
					`Days Left until ${formatDateMedium(vacationYear.to)}`,
					'All of them'
				)}
			{/if}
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
