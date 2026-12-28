<script lang="ts">
	type Theme = 'healthy' | 'warning' | 'critical';

	interface Segment {
		value: number;
		label: string;
		/** The text colour class of its arc */
		color: string;
	}

	interface Props {
		/** Clockwise from 12 o'clock */
		segments: Segment[];
		theme?: Theme;
		size?: number;
		strokeWidth?: number;
		centerLabel?: string;
		centerSubLabel?: string;
		class?: string;
	}

	let {
		segments,
		theme = 'healthy',
		size = 140,
		strokeWidth = 10,
		centerLabel = '',
		centerSubLabel = '',
		class: className = ''
	}: Props = $props();

	const radius = $derived((size - strokeWidth) / 2);
	const circumference = $derived(2 * Math.PI * radius);
	const total = $derived(segments.reduce((sum, s) => sum + s.value, 0));

	// Calculate segment arcs with offsets
	const segmentArcs = $derived.by(() => {
		if (total === 0) return [];

		const arcs: Array<{
			dashArray: string;
			dashOffset: number;
			color: string;
			label: string;
		}> = [];

		let cumulativeOffset = 0;

		segments.forEach((segment) => {
			if (segment.value === 0) return;

			const segmentLength = (segment.value / total) * circumference;

			arcs.push({
				dashArray: `${segmentLength} ${circumference - segmentLength}`,
				dashOffset: -cumulativeOffset,
				color: segment.color,
				label: segment.label
			});

			cumulativeOffset += segmentLength;
		});

		return arcs;
	});

	// Center label color based on theme (darker shade for contrast on white)
	const centerColor = $derived(
		theme === 'healthy'
			? 'text-mint-600'
			: theme === 'warning'
				? 'text-sunshine-600'
				: 'text-salmon-600'
	);
</script>

<div class="relative inline-flex items-center justify-center {className}">
	<svg width={size} height={size} class="-rotate-90">
		<!-- Background circle -->
		<circle
			cx={size / 2}
			cy={size / 2}
			r={radius}
			fill="none"
			stroke="currentColor"
			stroke-width={strokeWidth}
			class="text-sand-200"
		/>

		<!-- Segment circles (drawn in reverse order so first segment is on top) -->
		{#each segmentArcs.toReversed() as arc (arc.label)}
			<circle
				cx={size / 2}
				cy={size / 2}
				r={radius}
				fill="none"
				stroke="currentColor"
				stroke-width={strokeWidth}
				stroke-dasharray={arc.dashArray}
				stroke-dashoffset={arc.dashOffset}
				class={arc.color}
				style="transition: stroke-dasharray 0.5s ease, stroke-dashoffset 0.5s ease, stroke 0.3s ease"
			/>
		{/each}
	</svg>

	<!-- Center content -->
	<div class="absolute inset-0 flex flex-col items-center justify-center">
		{#if centerLabel}
			<span class="text-2xl font-bold {centerColor}">{centerLabel}</span>
		{/if}
		{#if centerSubLabel}
			<span class="text-xs text-ocean-500">{centerSubLabel}</span>
		{/if}
	</div>
</div>
