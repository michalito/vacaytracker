// User Types
export type Role = 'admin' | 'employee';

export interface EmailPreferences {
	vacationUpdates: boolean;
	weeklyDigest: boolean;
	teamNotifications: boolean;
}

export interface User {
	id: string;
	email: string;
	name: string;
	role: Role;
	startDate?: string;
	emailPreferences: EmailPreferences;
	createdAt?: string;
	updatedAt?: string;
}

/** What a user has of a vacation year, in days */
export interface Balance {
	/** The first and the last day of the vacation year */
	from: string;
	to: string;
	/** The yearly days with the admins' corrections */
	total: number;
	/** Approved days until today */
	used: number;
	/** Approved days from tomorrow on */
	upcoming: number;
	/** The days of requests that wait for a review */
	pending: number;
	/** What approvals can still take. Negative if more was approved than there is by now. */
	left: number;
	/** What new requests can still take: `left` without the pending days */
	available: number;
}

/** The first and the last day */
export type VacationYear = Pick<Balance, 'from' | 'to'>;

/** The balance that a correction is based on: its vacation year and what was left */
export type SeenBalance = Pick<Balance, 'from' | 'left'>;

/** A user as admins see them */
export interface ManagedUser extends User {
	/** Null if the user gets the company's default */
	yearlyDays: number | null;
	/** Of the current vacation year */
	balance: Balance;
}

// Vacation Types
export type VacationStatus = 'pending' | 'approved' | 'rejected';

export interface VacationRequest {
	id: string;
	userId: string;
	userName?: string;
	userEmail?: string;
	startDate: string;
	endDate: string;
	totalDays: number;
	reason?: string;
	status: VacationStatus;
	reviewedBy?: string;
	reviewedAt?: string;
	rejectionReason?: string;
	createdAt: string;
	updatedAt: string;
}

export interface TeamVacation {
	id: string;
	userId: string;
	userName: string;
	startDate: string;
	endDate: string;
	totalDays: number;
}

// Settings Types
export interface WeekendPolicy {
	excludeWeekends: boolean;
	excludedDays: number[];
}

export interface NewsletterConfig {
	enabled: boolean;
	frequency: 'weekly' | 'monthly';
	dayOfMonth: number;
}

export interface Settings {
	id: string;
	weekendPolicy: WeekendPolicy;
	newsletter: NewsletterConfig & { lastSentAt?: string | null };
	defaultVacationDays: number;
	vacationResetMonth: number;
	updatedAt: string;
}

/** The settings that an admin can change */
export interface SettingsForm {
	weekendPolicy: WeekendPolicy;
	newsletter: NewsletterConfig;
	defaultVacationDays: number;
	vacationResetMonth: number;
}

// API Types
export interface ApiError {
	code: string;
	message: string;
	details?: Record<string, unknown>;
}

export interface PaginationInfo {
	page: number;
	limit: number;
	total: number;
	totalPages: number;
}

export interface LoginResponse {
	token: string;
	user: User;
}

export interface VacationListResponse {
	requests: VacationRequest[];
	total: number;
}

/** The user's own requests and balances, read at the same moment */
export interface OwnVacationListResponse extends VacationListResponse {
	/** Of the current vacation year and the next, in this order */
	balances: Balance[];
}

export interface TeamVacationResponse {
	vacations: TeamVacation[];
	month: number;
	year: number;
}

export interface UserListResponse {
	users: ManagedUser[];
	pagination: PaginationInfo;
	/** What the balances are of */
	vacationYear: VacationYear;
	/** Days left of all matching users, not only of this page. */
	totalBalance: number;
}

// Form Types
export interface CreateVacationForm {
	startDate: string;
	endDate: string;
	reason?: string;
}

export interface CreateUserForm {
	email: string;
	password: string;
	name: string;
	role: Role;
	/** Without it, the user gets the company's default */
	yearlyDays?: number;
	/** Days left in the current vacation year, if it is not all of them */
	daysLeft?: number;
	/** The first day of the vacation year that `daysLeft` is for. Refused if it is over. */
	expectedFrom?: string;
	startDate?: string;
}

export interface UpdateUserForm {
	email?: string;
	name?: string;
	role?: Role;
	/** Null gives the user the company's default */
	yearlyDays?: number | null;
	/** An empty string removes the date */
	startDate?: string;
}

// Newsletter Types
export interface NewsletterPreview {
	frequency: NewsletterConfig['frequency'];
	subject: string;
	htmlBody: string;
	textBody: string;
	recipients: string[];
	recipientCount: number;
}

export interface NewsletterSendResponse {
	success: boolean;
	recipientCount: number;
	message: string;
}

// Email Testing Types
export type EmailTemplateType =
	| 'welcome'
	| 'password_reset'
	| 'request_submitted'
	| 'request_approved'
	| 'request_rejected'
	| 'admin_notification'
	| 'newsletter';

export interface TestEmailResponse {
	success: boolean;
	template: EmailTemplateType;
	sentTo: string;
	message: string;
}

export interface EmailPreviewResponse {
	template: EmailTemplateType;
	subject: string;
	htmlBody: string;
	textBody: string;
}
