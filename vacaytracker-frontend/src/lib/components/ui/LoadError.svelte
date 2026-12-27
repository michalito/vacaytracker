<script lang="ts">
	import Button from './Button.svelte';
	import { CloudOff } from 'lucide-svelte';

	interface Props {
		/** What could not be loaded, as a full sentence without a period. */
		message: string;
		/** What the failure means for the user */
		hint?: string;
		onRetry: () => void;
	}

	let { message, hint = 'What you see here may be out of date.', onRetry }: Props = $props();
</script>

<div
	role="alert"
	class="flex flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning/10 p-4"
>
	<CloudOff class="h-5 w-5 shrink-0 text-warning" aria-hidden="true" />
	<div class="min-w-0 flex-1">
		<p class="font-medium text-ocean-800">{message}</p>
		<p class="text-sm text-ocean-600">{hint}</p>
	</div>
	<Button variant="outline" size="sm" onclick={onRetry}>Try again</Button>
</div>
