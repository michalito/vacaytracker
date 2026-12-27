<script lang="ts">
	import { vacation } from '#lib/stores/vacation.svelte.js';
	import Button from '#lib/components/ui/Button.svelte';
	import { CloudOff } from 'lucide-svelte';
</script>

<!-- Belongs on every page that shows the balance: it may be outdated when loading failed -->
{#if vacation.error}
	<div
		role="alert"
		class="flex flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning/10 p-4"
	>
		<CloudOff class="h-5 w-5 shrink-0 text-warning" aria-hidden="true" />
		<div class="min-w-0 flex-1">
			<p class="font-medium text-ocean-800">Your balance and requests could not be loaded</p>
			<p class="text-sm text-ocean-600">What you see here may be out of date.</p>
		</div>
		<Button variant="outline" size="sm" onclick={() => vacation.fetchRequests({ force: true })}>
			Try again
		</Button>
	</div>
{/if}
