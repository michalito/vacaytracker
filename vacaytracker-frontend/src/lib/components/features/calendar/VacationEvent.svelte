<script lang="ts">
	import { clsx } from 'clsx';
	import type { TeamVacation } from '#lib/types/index.js';
	import { getUserColor } from '#lib/utils/colors.js';
	import { formatDateRangeShort } from '#lib/utils/date.js';
	import Tooltip from '#lib/components/ui/Tooltip.svelte';

	type EventPosition = 'start' | 'middle' | 'end' | 'single';

	interface Props {
		vacation: TeamVacation;
		showName?: boolean;
		position?: EventPosition;
		compact?: boolean;
		class?: string;
	}

	let {
		vacation,
		showName = true,
		position = 'single',
		compact = false,
		class: className = ''
	}: Props = $props();

	const color = $derived(getUserColor(vacation.userId));
	const daysLabel = $derived(vacation.totalDays === 1 ? 'day' : 'days');

	const borderRadius = $derived.by(() => {
		switch (position) {
			case 'start':
				return 'rounded-l-full rounded-r-none';
			case 'middle':
				return 'rounded-none';
			case 'end':
				return 'rounded-r-full rounded-l-none';
			default:
				return 'rounded-full';
		}
	});
</script>

<Tooltip placement="top">
	{#snippet content()}
		<div class="text-center">
			<div class="font-medium">{vacation.userName}</div>
			<div class="text-ocean-200 text-xs mt-0.5">
				{formatDateRangeShort(vacation.startDate, vacation.endDate)}
			</div>
			<div class="text-ocean-300 text-xs">
				{vacation.totalDays}
				{daysLabel}
			</div>
		</div>
	{/snippet}
	{#snippet child({ props })}
		<div
			{...props}
			class={clsx(
				color.combined,
				borderRadius,
				compact ? 'text-xs px-2 py-0.5' : 'text-sm px-3 py-1',
				'truncate cursor-default shadow-sm',
				'transition-shadow duration-200 hover:shadow-md',
				'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ocean-500',
				className
			)}
		>
			{#if showName}
				{vacation.userName}
			{:else}
				<span class="sr-only">{vacation.userName}</span>
			{/if}
		</div>
	{/snippet}
</Tooltip>
