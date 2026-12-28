<script lang="ts">
	import type { NewsletterConfig, NewsletterPreview } from '#lib/types/index.js';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Checkbox from '#lib/components/ui/Checkbox.svelte';
	import Select from '#lib/components/ui/Select.svelte';
	import Modal from '#lib/components/ui/Modal.svelte';
	import { Mail, Send, Eye } from 'lucide-svelte';
	import { adminApi } from '#lib/api/admin.js';
	import { isStateConflict } from '#lib/api/client.js';
	import { admin } from '#lib/stores/admin.svelte.js';
	import { toast } from '#lib/stores/toast.svelte.js';

	interface Props {
		config: NewsletterConfig;
	}

	let { config = $bindable() }: Props = $props();
	let isSending = $state(false);
	let isLoadingPreview = $state(false);
	let preview = $state<NewsletterPreview | null>(null);
	let previewOpen = $state(false);
	// The server makes the newsletter with the saved frequency
	const isFrequencySaved = $derived(config.frequency === admin.settings?.newsletter.frequency);

	const frequencyOptions = [
		{ value: 'weekly', label: 'Weekly' },
		{ value: 'monthly', label: 'Monthly' }
	];
	// The days that every month has
	const dayOptions = Array.from({ length: 28 }, (_, index) => {
		const day = String(index + 1);
		return { value: day, label: day };
	});

	/** The frequency is that of the newsletter that the admin sees */
	async function sendNow(frequency: NewsletterConfig['frequency']) {
		isSending = true;
		try {
			const result = await admin.sendNewsletter(frequency);
			toast.add(result.recipientCount > 0 ? 'success' : 'info', result.message);
		} catch (error) {
			// By now it is not the newsletter in the preview
			if (isStateConflict(error)) previewOpen = false;
			toast.error(
				'Failed to send the newsletter',
				error instanceof Error ? error.message : undefined
			);
		} finally {
			isSending = false;
		}
	}

	async function handlePreview() {
		isLoadingPreview = true;
		const { frequency } = config;
		try {
			const newsletter = await adminApi.getNewsletterPreview();
			// It is no longer the newsletter that is being set up
			if (config.frequency !== frequency) return;
			preview = newsletter;
			previewOpen = true;
		} catch (error) {
			toast.error('Failed to load the preview', error instanceof Error ? error.message : undefined);
		} finally {
			isLoadingPreview = false;
		}
	}

	function formatLastSent(lastSentAt: string | null | undefined): string {
		if (!lastSentAt) return 'Never';
		return new Date(lastSentAt).toLocaleDateString('en-US', {
			year: 'numeric',
			month: 'long',
			day: 'numeric',
			hour: '2-digit',
			minute: '2-digit'
		});
	}
</script>

<Card>
	{#snippet header()}
		<div class="flex items-center justify-between">
			<div class="flex items-center gap-2">
				<Mail class="w-5 h-5 text-ocean-500" />
				<h2 class="text-lg font-semibold text-ocean-700">Newsletter Settings</h2>
			</div>
			{#if config.enabled}
				<div class="flex gap-2">
					<Button
						variant="outline"
						size="sm"
						onclick={handlePreview}
						loading={isLoadingPreview}
						disabled={!isFrequencySaved}
					>
						<Eye class="w-4 h-4 mr-1" />
						Preview
					</Button>
					<Button
						size="sm"
						onclick={() => sendNow(config.frequency)}
						loading={isSending}
						disabled={!isFrequencySaved}
					>
						<Send class="w-4 h-4 mr-1" />
						Send Now
					</Button>
				</div>
			{/if}
		</div>
	{/snippet}

	<div class="space-y-4">
		<p class="text-sm text-ocean-600">Configure automatic email digests for your team.</p>

		<label class="flex items-center gap-3 cursor-pointer">
			<Checkbox bind:checked={config.enabled} />
			<div>
				<p class="font-medium text-ocean-800">Enable newsletter</p>
				<p class="text-sm text-ocean-500">
					Send vacation summaries to everyone who subscribed to them
				</p>
			</div>
		</label>

		{#if config.enabled}
			<div class="pt-4 border-t border-ocean-100/50 space-y-4">
				<Select
					label="Frequency"
					value={config.frequency}
					options={frequencyOptions}
					onchange={(value) => (config.frequency = value as NewsletterConfig['frequency'])}
				/>
				{#if !isFrequencySaved}
					<p class="text-sm text-ocean-600" role="status">
						Save the new frequency to preview or send the newsletter.
					</p>
				{/if}

				{#if config.frequency === 'monthly'}
					<Select
						label="Day of Month"
						value={String(config.dayOfMonth)}
						options={dayOptions}
						onchange={(value) => (config.dayOfMonth = Number(value))}
					/>
				{:else}
					<p class="text-sm text-ocean-600">Newsletter will be sent every Monday.</p>
				{/if}

				<div class="pt-4 border-t border-ocean-100/50">
					<p class="text-sm text-ocean-600">
						<strong>Last sent:</strong>
						{formatLastSent(admin.settings?.newsletter.lastSentAt)}
					</p>
				</div>
			</div>
		{/if}
	</div>
</Card>

<!-- Preview Dialog -->
<Modal
	bind:open={previewOpen}
	title="Newsletter Preview"
	icon={Eye}
	size="xl"
	closeLabel="Close preview"
	isSubmitting={isSending}
	onClosed={() => (preview = null)}
>
	{#snippet description()}
		{#if preview}
			Will be sent to {preview.recipientCount}
			recipient{preview.recipientCount !== 1 ? 's' : ''}
		{/if}
	{/snippet}

	{#if preview}
		<div class="border-b border-ocean-100/50 bg-ocean-50/30 px-4 py-3">
			<p class="text-sm text-ocean-700">
				<strong>Subject:</strong>
				{preview.subject}
			</p>
		</div>
		<div class="p-4">
			<!-- Sandboxed: the newsletter is a full HTML document whose styles must not leak into the app -->
			<iframe
				title="Newsletter preview"
				srcdoc={preview.htmlBody}
				sandbox=""
				class="h-[60vh] w-full rounded-xl border-0 bg-white shadow-sm"
			></iframe>
		</div>
	{/if}

	{#snippet footer()}
		<Button variant="outline" disabled={isSending} onclick={() => (previewOpen = false)}>
			Close
		</Button>
		<Button onclick={() => preview && sendNow(preview.frequency)} loading={isSending}>
			<Send class="mr-1 h-4 w-4" aria-hidden="true" />
			Send Now
		</Button>
	{/snippet}
</Modal>
