<script lang="ts">
	import { untrack } from 'svelte';

	// Test-only: calls `setup` while it is created, and `run` inside an $effect, the way a page or
	// component calls a store command
	let { run, setup }: { run?: () => void; setup?: () => void } = $props();

	untrack(() => setup?.());

	$effect(() => {
		run?.();
	});
</script>
