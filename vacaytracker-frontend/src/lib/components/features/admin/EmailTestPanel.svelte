<script lang="ts">
	import type { EmailTemplateType, EmailPreviewResponse } from '#lib/types/index.js';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Modal from '#lib/components/ui/Modal.svelte';
	import {
		Mail,
		Send,
		KeyRound,
		UserPlus,
		Clock,
		CheckCircle,
		XCircle,
		Bell,
		Eye,
		Newspaper
	} from 'lucide-svelte';
	import { adminApi } from '#lib/api/admin.js';
	import { toast } from '#lib/stores/toast.svelte.js';

	interface EmailTemplate {
		id: EmailTemplateType;
		name: string;
		description: string;
		icon: typeof Mail;
		color: string;
	}

	const templates: EmailTemplate[] = [
		{
			id: 'welcome',
			name: 'Welcome Email',
			description: 'Sent to new users with login credentials',
			icon: UserPlus,
			color: 'text-ocean-500'
		},
		{
			id: 'password_reset',
			name: 'New Password',
			description: 'Sent when an admin sets a new password',
			icon: KeyRound,
			color: 'text-ocean-500'
		},
		{
			id: 'request_submitted',
			name: 'Request Submitted',
			description: 'Confirmation when vacation is requested',
			icon: Clock,
			color: 'text-warning'
		},
		{
			id: 'request_approved',
			name: 'Request Approved',
			description: 'Notification when request is approved',
			icon: CheckCircle,
			color: 'text-success'
		},
		{
			id: 'request_rejected',
			name: 'Request Rejected',
			description: 'Notification when request is rejected',
			icon: XCircle,
			color: 'text-error'
		},
		{
			id: 'admin_notification',
			name: 'Admin Notification',
			description: 'Alert to admins for new pending requests',
			icon: Bell,
			color: 'text-purple-500'
		},
		{
			id: 'newsletter',
			name: 'Newsletter',
			description: 'Summary for everyone who subscribed to it',
			icon: Newspaper,
			color: 'text-ocean-600'
		}
	];

	let sendingTemplate = $state<EmailTemplateType | null>(null);
	let previewingTemplate = $state<EmailTemplateType | null>(null);
	let preview = $state<{ template: EmailTemplate; email: EmailPreviewResponse } | null>(null);
	let previewOpen = $state(false);

	async function sendTestEmail(template: EmailTemplate) {
		sendingTemplate = template.id;
		try {
			const result = await adminApi.sendTestEmail(template.id);
			toast.success(result.message);
		} catch (error) {
			toast.error(
				'Failed to send the test email',
				error instanceof Error ? error.message : undefined
			);
		} finally {
			sendingTemplate = null;
		}
	}

	async function previewEmail(template: EmailTemplate) {
		previewingTemplate = template.id;
		try {
			preview = { template, email: await adminApi.previewEmail(template.id) };
			previewOpen = true;
		} catch (error) {
			toast.error('Failed to load the preview', error instanceof Error ? error.message : undefined);
		} finally {
			previewingTemplate = null;
		}
	}

	function sendFromPreview() {
		if (!preview) return;
		previewOpen = false;
		sendTestEmail(preview.template);
	}
</script>

<Card>
	{#snippet header()}
		<div class="flex items-center gap-2">
			<Mail class="w-5 h-5 text-ocean-500" />
			<h2 class="text-lg font-semibold text-ocean-700">Email Templates</h2>
		</div>
	{/snippet}

	<div class="space-y-4">
		<p class="text-sm text-ocean-600">
			Preview or send test emails to yourself to see how each template looks.
		</p>

		<div class="grid gap-3">
			{#each templates as template (template.id)}
				{const Icon = $derived(template.icon)}
				<div
					class="flex items-center justify-between p-3 bg-sand-50 rounded-lg border border-sand-200"
				>
					<div class="flex items-center gap-3">
						<div class="p-2 bg-white rounded-md shadow-sm">
							<Icon class="w-5 h-5 {template.color}" />
						</div>
						<div>
							<p class="font-medium text-ocean-800">{template.name}</p>
							<p class="text-xs text-ocean-500">{template.description}</p>
						</div>
					</div>
					<div class="flex gap-2">
						<Button
							variant="outline"
							size="sm"
							onclick={() => previewEmail(template)}
							loading={previewingTemplate === template.id}
							disabled={sendingTemplate !== null || previewingTemplate !== null}
						>
							<Eye class="w-4 h-4 mr-1" />
							Preview
						</Button>
						<Button
							variant="primary"
							size="sm"
							onclick={() => sendTestEmail(template)}
							loading={sendingTemplate === template.id}
							disabled={sendingTemplate !== null || previewingTemplate !== null}
						>
							<Send class="w-4 h-4 mr-1" />
							Send
						</Button>
					</div>
				</div>
			{/each}
		</div>

		<p class="text-xs text-ocean-500 pt-2 border-t border-sand-200">
			<strong>Note:</strong> Test emails are sent to your admin email address. They use sample data, except
			for the newsletter: it is today's, with the real balances.
		</p>
	</div>
</Card>

<!-- Preview Dialog -->
<Modal
	bind:open={previewOpen}
	title={preview ? `${preview.template.name} Preview` : 'Email Preview'}
	icon={Eye}
	size="xl"
	closeLabel="Close preview"
	onClosed={() => (preview = null)}
>
	{#snippet description()}
		{#if preview}
			<strong>Subject:</strong> {preview.email.subject}
		{/if}
	{/snippet}

	{#if preview}
		<div class="bg-ocean-50/30 p-4">
			<!-- Sandboxed: the template is a full HTML document whose styles must not leak into the app -->
			<iframe
				title="{preview.template.name} preview"
				srcdoc={preview.email.htmlBody}
				sandbox=""
				class="h-[60vh] w-full rounded-xl border-0 bg-white shadow-sm"
			></iframe>
		</div>
	{/if}

	{#snippet footer()}
		<Button variant="outline" onclick={() => (previewOpen = false)}>Close</Button>
		<Button onclick={sendFromPreview} loading={sendingTemplate !== null} disabled={!preview}>
			<Send class="mr-1 h-4 w-4" aria-hidden="true" />
			Send Test Email
		</Button>
	{/snippet}
</Modal>
