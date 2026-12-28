import { request } from './client';
import type {
	ManagedUser,
	UserListResponse,
	VacationRequest,
	SeenBalance,
	Settings,
	SettingsForm,
	CreateUserForm,
	UpdateUserForm,
	NewsletterConfig,
	NewsletterPreview,
	NewsletterSendResponse,
	TestEmailResponse,
	EmailTemplateType,
	EmailPreviewResponse
} from '#lib/types/index.js';
import type { Changes } from '#lib/utils/changes.js';

export const adminApi = {
	// Users
	listUsers: (params?: {
		page?: number;
		limit?: number;
		role?: string;
		search?: string;
	}): Promise<UserListResponse> => {
		const searchParams = new URLSearchParams();
		if (params?.page) searchParams.set('page', params.page.toString());
		if (params?.limit) searchParams.set('limit', params.limit.toString());
		if (params?.role) searchParams.set('role', params.role);
		if (params?.search) searchParams.set('search', params.search);

		const query = searchParams.toString();
		return request(`/admin/users${query ? `?${query}` : ''}`);
	},

	createUser: (data: CreateUserForm): Promise<ManagedUser> => {
		return request('/admin/users', {
			method: 'POST',
			body: JSON.stringify(data)
		});
	},

	getUser: (id: string): Promise<ManagedUser> => {
		return request(`/admin/users/${id}`);
	},

	updateUser: (id: string, data: UpdateUserForm): Promise<ManagedUser> => {
		return request(`/admin/users/${id}`, {
			method: 'PUT',
			body: JSON.stringify(data)
		});
	},

	setPassword: (id: string, password: string): Promise<void> => {
		return request(`/admin/users/${id}/password`, {
			method: 'PUT',
			body: JSON.stringify({ password })
		});
	},

	deleteUser: (id: string): Promise<void> => {
		return request(`/admin/users/${id}`, { method: 'DELETE' });
	},

	/** Refused if the balance is no longer the one that the admin has seen */
	setDaysLeft: (id: string, daysLeft: number, seen: SeenBalance): Promise<ManagedUser> => {
		return request(`/admin/users/${id}/balance`, {
			method: 'PUT',
			body: JSON.stringify({ daysLeft, expectedFrom: seen.from, expectedDaysLeft: seen.left })
		});
	},

	// Vacation Management
	pendingRequests: (): Promise<{ requests: VacationRequest[]; total: number }> => {
		return request('/admin/vacation/pending');
	},

	reviewRequest: (
		id: string,
		status: 'approved' | 'rejected',
		reason?: string
	): Promise<VacationRequest> => {
		return request(`/admin/vacation/${id}/review`, {
			method: 'PUT',
			body: JSON.stringify({ status, reason })
		});
	},

	// Settings
	getSettings: (): Promise<Settings> => {
		return request('/admin/settings');
	},

	updateSettings: (data: Changes<SettingsForm>): Promise<Settings> => {
		return request('/admin/settings', {
			method: 'PUT',
			body: JSON.stringify(data)
		});
	},

	// Newsletter
	/** Sends the newsletter if it still has the frequency that the admin has seen */
	sendNewsletter: (
		expectedFrequency: NewsletterConfig['frequency']
	): Promise<NewsletterSendResponse> => {
		return request('/admin/newsletter/send', {
			method: 'POST',
			body: JSON.stringify({ expectedFrequency })
		});
	},

	getNewsletterPreview: (): Promise<NewsletterPreview> => {
		return request('/admin/newsletter/preview');
	},

	// Email Testing
	sendTestEmail: (template: EmailTemplateType): Promise<TestEmailResponse> => {
		return request('/admin/email/test', {
			method: 'POST',
			body: JSON.stringify({ template })
		});
	},

	previewEmail: (template: EmailTemplateType): Promise<EmailPreviewResponse> => {
		return request('/admin/email/preview', {
			method: 'POST',
			body: JSON.stringify({ template })
		});
	}
};
