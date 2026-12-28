<script lang="ts">
	import { clsx } from 'clsx';

	interface Props {
		variant: 'text' | 'avatar' | 'circle';
		width?: string;
		height?: string;
		class?: string;
	}

	let { variant, width, height, class: className = '' }: Props = $props();

	const variantStyles = {
		text: 'h-4 rounded',
		avatar: 'w-10 h-10 rounded-full',
		circle: 'rounded-full'
	};
</script>

<div
	class={clsx('skeleton-shimmer', variantStyles[variant], className)}
	style:width
	style:height
	role="status"
	aria-label="Loading"
></div>
