<script lang="ts">
	import MultiSegmentRing from '#lib/components/ui/MultiSegmentRing.svelte';
	import Tooltip from '#lib/components/ui/Tooltip.svelte';
	import { Palmtree, CheckCircle, Hourglass, Plane, Info, Umbrella } from 'lucide-svelte';
	import { clock } from '#lib/stores/clock.svelte.js';
	import { daysBetween, formatDateMedium, parseISODate } from '#lib/utils/date.js';
	import type { Balance, VacationRequest } from '#lib/types/index.js';

	type Theme = 'healthy' | 'warning' | 'critical';

	interface Props {
		/** Of the current vacation year */
		balance: Balance;
		/** Of the vacation year after it */
		nextBalance?: Balance;
		nextVacation?: VacationRequest | null;
	}

	let { balance, nextBalance, nextVacation = null }: Props = $props();

	const available = $derived(balance.available);
	const percentage = $derived(
		balance.total > 0 ? Math.round((Math.max(0, available) / balance.total) * 100) : 0
	);

	// Determine theme based on available percentage (spa/resort traffic light)
	const theme = $derived<Theme>(
		percentage > 50 ? 'healthy' : percentage >= 20 ? 'warning' : 'critical'
	);

	// Spa/Resort colors. The icons have a darker shade for contrast.
	const availableColors = $derived(
		{
			healthy: { color: 'text-mint-400', dot: 'bg-mint-400', iconColor: 'text-mint-600' },
			warning: {
				color: 'text-sunshine-400',
				dot: 'bg-sunshine-400',
				iconColor: 'text-sunshine-600'
			},
			critical: { color: 'text-salmon-400', dot: 'bg-salmon-400', iconColor: 'text-salmon-600' }
		}[theme]
	);

	// The parts of the ring, clockwise from 12 o'clock, and of the legend beside it
	const parts = $derived([
		{ label: 'days available', days: available, icon: Palmtree, ...availableColors },
		{
			label: 'days waiting for approval',
			days: balance.pending,
			icon: Hourglass,
			color: 'text-ocean-500',
			dot: 'bg-ocean-500',
			iconColor: 'text-ocean-600'
		},
		{
			label: 'days upcoming',
			days: balance.upcoming,
			icon: Plane,
			color: 'text-caribbean-400',
			dot: 'bg-caribbean-400',
			iconColor: 'text-caribbean-500'
		},
		{
			label: 'days used',
			days: balance.used,
			icon: CheckCircle,
			color: 'text-stone-300',
			dot: 'bg-stone-300',
			iconColor: 'text-stone-400'
		}
	]);

	const daysUntilVacation = $derived(
		nextVacation ? daysBetween(clock.today, nextVacation.startDate) : null
	);

	// Format date range for display (e.g., "Dec 23-27")
	const formattedDateRange = $derived.by(() => {
		if (!nextVacation) return '';
		const start = parseISODate(nextVacation.startDate);
		const end = parseISODate(nextVacation.endDate);
		const startMonth = start.toLocaleDateString('en-US', { month: 'short' });
		const endMonth = end.toLocaleDateString('en-US', { month: 'short' });
		const startDay = start.getDate();
		const endDay = end.getDate();

		if (startMonth === endMonth) {
			return `${startMonth} ${startDay}-${endDay}`;
		}
		return `${startMonth} ${startDay} - ${endMonth} ${endDay}`;
	});

	// Dynamic message for next vacation
	const nextVacationMessage = $derived.by(() => {
		if (daysUntilVacation === null) return '';
		if (daysUntilVacation <= 0) return 'Enjoy your time off!';
		if (daysUntilVacation <= 7) return 'Time to start packing!';
		if (daysUntilVacation <= 30) return 'The countdown is on!';
		return 'Something to look forward to!';
	});

	// Dynamic message based on balance (when no upcoming vacation)
	const balanceMessage = $derived.by(() => {
		if (available <= 0) return 'All adventured out this year!';
		if (percentage > 60) return 'Plenty of beach days ahead!';
		if (percentage > 30) return 'Still time for an adventure';
		return "Don't let these days slip away!";
	});
</script>

<div
	class="bg-white/90 backdrop-blur-sm rounded-xl shadow-md border border-white/40 p-6
		hover:shadow-lg transition-shadow duration-200"
>
	<!-- Header -->
	<div class="flex items-start justify-between mb-6">
		<div>
			<h2 class="text-lg font-semibold text-ocean-700">Your Vacation Balance</h2>
			<p class="text-sm text-ocean-500">
				{formatDateMedium(balance.from)} – {formatDateMedium(balance.to)}
			</p>
		</div>
		<Tooltip
			content="The days you can still request in this vacation year. Approved vacations and pending requests are already deducted."
			placement="left"
		>
			{#snippet child({ props })}
				<button
					type="button"
					{...props}
					aria-label="About your vacation balance"
					class="p-1.5 rounded-full text-ocean-400 hover:text-ocean-600 hover:bg-ocean-100 transition-colors cursor-pointer"
				>
					<Info class="w-4 h-4" aria-hidden="true" />
				</button>
			{/snippet}
		</Tooltip>
	</div>

	<!-- Content -->
	<div class="flex flex-col md:flex-row gap-6 items-center md:items-start">
		<!-- Ring Section -->
		<div class="flex-shrink-0">
			<MultiSegmentRing
				segments={parts.map(({ label, days, color }) => ({
					label,
					color,
					value: Math.max(0, days)
				}))}
				{theme}
				size={140}
				strokeWidth={12}
				centerLabel={String(available)}
				centerSubLabel={`of ${balance.total} days`}
			/>
		</div>

		<!-- Stats Section -->
		<div class="flex-1 w-full space-y-3">
			{#each parts as part, index (part.label)}
				{#if index === 0 || part.days > 0}
					{const Icon = $derived(part.icon)}
					<div class="flex items-center gap-3">
						<div class="w-3 h-3 rounded-full {part.dot}"></div>
						<div class="flex items-center gap-2">
							<Icon class="w-4 h-4 {part.iconColor}" />
							<span class="text-ocean-800 font-semibold tabular-nums min-w-[2ch] text-right">
								{part.days}
							</span>
							<span class="text-ocean-500 text-sm">{part.label}</span>
						</div>
					</div>
				{/if}
			{/each}
			{#if nextBalance}
				<p class="text-sm text-ocean-500">
					From {formatDateMedium(nextBalance.from)}: {nextBalance.available} of {nextBalance.total} days
					available
				</p>
			{/if}
		</div>
	</div>

	<!-- Dynamic Status Message -->
	<div class="mt-5 pt-4 border-t border-ocean-100/50">
		{#if nextVacation}
			<div class="flex items-center gap-2">
				<div class="p-1.5 rounded-lg bg-caribbean-400/15">
					<Umbrella class="w-4 h-4 text-caribbean-500" />
				</div>
				<span class="font-medium text-ocean-700">
					{daysUntilVacation !== null && daysUntilVacation <= 0 ? 'Current' : 'Next'} escape: {formattedDateRange}
				</span>
				{#if daysUntilVacation !== null && daysUntilVacation > 0}
					<span class="text-sm text-ocean-400">({daysUntilVacation} days)</span>
				{/if}
			</div>
			<p class="text-sm text-ocean-500 mt-2 italic pl-9">{nextVacationMessage}</p>
		{:else}
			<p class="text-sm text-ocean-500 italic text-center md:text-left">{balanceMessage}</p>
		{/if}
	</div>
</div>
