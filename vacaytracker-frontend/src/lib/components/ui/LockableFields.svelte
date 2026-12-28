<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		/** Set while the fields are being sent: an edit made then would be lost. */
		locked: boolean;
		class?: string;
		children: Snippet;
	}

	let { locked, class: className, children }: Props = $props();

	let fieldset: HTMLFieldSetElement;
	let focused: Element | null = null;

	// A disabled field loses the focus. Give it back, unless the user has gone somewhere else.
	$effect.pre(() => {
		if (locked) focused = document.activeElement;
	});
	$effect(() => {
		if (locked) return;
		if (
			focused instanceof HTMLElement &&
			fieldset.contains(focused) &&
			document.activeElement === document.body
		) {
			focused.focus();
		}
		focused = null;
	});
</script>

<fieldset bind:this={fieldset} disabled={locked} role="presentation" class={className}>
	{@render children()}
</fieldset>
