import { http, type SessionResponse } from './http'
import type {
  Application,
  Attendance,
  AvailabilitySlot,
  Category,
  Dashboard,
  Establishment,
  EventItem,
  EventListItem,
  Experience,
  FreelancerPublic,
  Me,
  NotificationItem,
  Opportunity,
  Paged,
  Payment,
  PendingReview,
  Professional,
  Report,
  Review,
  ScheduleItem,
  Skill,
  User,
} from '@/types/domain'

const data = <T>(p: Promise<{ data: T }>) => p.then((r) => r.data)
type Query = Record<string, string | number | boolean | undefined | null>
const clean = (q: Query) => Object.fromEntries(Object.entries(q).filter(([, v]) => v !== '' && v !== undefined && v !== null))

export const accountApi = {
  me: () => data<Me>(http.get('/me')),
  update: (body: Record<string, string>) => data<Me>(http.put('/me', body)),
  changePassword: (current_password: string, new_password: string) =>
    data(http.post('/me/password', { current_password, new_password })),
  professional: () => data<Professional>(http.get('/me/professional')),
  setSkills: (skills: Skill[]) => data(http.put('/me/skills', skills)),
  addExperience: (body: Omit<Experience, 'id'>) => data<Experience>(http.post('/me/experiences', body)),
  deleteExperience: (id: string) => data(http.delete(`/me/experiences/${id}`)),
  setAvailability: (slots: AvailabilitySlot[]) => data(http.put('/me/availability', slots)),
  freelancer: (id: string) => data<FreelancerPublic>(http.get(`/freelancers/${id}`)),
  uploadPhoto: (file: File) => {
    const form = new FormData()
    form.append('photo', file)
    return data<Me>(http.put('/me/photo', form, { timeout: 60_000 }))
  },
  deletePhoto: () => data<Me>(http.delete('/me/photo')),
}

export const securityApi = {
  verifyEmail: (token: string) => data(http.post('/auth/verify-email', { token })),
  resendVerification: () => data(http.post('/me/verify-email/resend')),
  forgotPassword: (email: string) => data(http.post('/auth/forgot-password', { email })),
  resetPassword: (token: string, password: string) => data(http.post('/auth/reset-password', { token, password })),
  mfaSetup: (password: string) => data<{ secret: string; otpauth_uri: string }>(http.post('/me/mfa/setup', { password })),
  mfaEnable: (code: string) =>
    data<SessionResponse & { recovery_codes: string[] }>(http.post('/me/mfa/enable', { code })),
  mfaDisable: (password: string, code: string) => data(http.post('/me/mfa/disable', { password, code })),
  recoveryCodes: (code: string) => data<{ recovery_codes: string[] }>(http.post('/me/mfa/recovery-codes', { code })),
}

export const catalogApi = {
  categories: () => data<Category[]>(http.get('/categories')),
  createCategory: (body: { name: string; description: string }) => data<Category>(http.post('/admin/categories', body)),
  updateCategory: (id: string, body: { name: string; description: string; is_active: boolean }) =>
    data<Category>(http.put(`/admin/categories/${id}`, body)),
  establishments: (q: Query = {}) => data<Paged<Establishment>>(http.get('/establishments', { params: clean(q) })),
  establishment: (id: string) => data<Establishment>(http.get(`/establishments/${id}`)),
  createEstablishment: (body: Partial<Establishment>) => data<Establishment>(http.post('/establishments', body)),
  updateEstablishment: (id: string, body: Partial<Establishment>) => data<Establishment>(http.put(`/establishments/${id}`, body)),
  deleteEstablishment: (id: string) => data(http.delete(`/establishments/${id}`)),
}

export interface OpportunityInput {
  event_id: string
  category_id: string
  title: string
  description: string
  requirements?: string
  additional_info?: string
  slots: number
  pay_amount_cents: number
  pay_type: string
  starts_at?: string
  ends_at?: string
  application_deadline?: string
}

export const eventsApi = {
  list: (q: Query = {}) => data<Paged<EventListItem>>(http.get('/events', { params: clean(q) })),
  get: (id: string) => data<{ event: EventItem; opportunities: Opportunity[] }>(http.get(`/events/${id}`)),
  create: (body: { establishment_id: string; name: string; description?: string; starts_at: string; ends_at: string }) =>
    data<EventItem>(http.post('/events', body)),
  update: (id: string, body: { establishment_id: string; name: string; description?: string; starts_at: string; ends_at: string }) =>
    data<EventItem>(http.put(`/events/${id}`, body)),
  cancel: (id: string, reason: string) => data(http.post(`/events/${id}/cancel`, { reason })),
  start: (id: string) => data<EventItem>(http.post(`/events/${id}/start`)),
  complete: (id: string) => data<EventItem>(http.post(`/events/${id}/complete`)),
  roster: (id: string) => data<ScheduleItem[]>(http.get(`/events/${id}/roster`)),
}

export const opportunitiesApi = {
  search: (q: Query) => data<Paged<Opportunity>>(http.get('/opportunities', { params: clean(q) })),
  get: (id: string) => data<{ opportunity: Opportunity; my_application: Application | null }>(http.get(`/opportunities/${id}`)),
  create: (body: OpportunityInput) => data<Opportunity>(http.post('/opportunities', body)),
  update: (id: string, body: OpportunityInput) => data<Opportunity>(http.put(`/opportunities/${id}`, body)),
  cancel: (id: string, reason: string) => data(http.post(`/opportunities/${id}/cancel`, { reason })),
  apply: (id: string, message: string) => data<Application>(http.post(`/opportunities/${id}/applications`, { message })),
  applications: (id: string, status = '') =>
    data<Application[]>(http.get(`/opportunities/${id}/applications`, { params: clean({ status }) })),
}

export const applicationsApi = {
  mine: (q: Query = {}) => data<Paged<Application>>(http.get('/me/applications', { params: clean(q) })),
  approve: (id: string, note = '') => data(http.post(`/applications/${id}/approve`, { note })),
  reject: (id: string, note = '') => data(http.post(`/applications/${id}/reject`, { note })),
  withdraw: (id: string) => data(http.post(`/applications/${id}/withdraw`)),
}

export const scheduleApi = {
  list: (q: Query) => data<ScheduleItem[]>(http.get('/schedule', { params: clean(q) })),
  cancel: (workerId: string, reason: string) => data(http.post(`/workers/${workerId}/cancel`, { reason })),
  checkIn: (workerId: string, coords?: { latitude: number; longitude: number }) =>
    data<Attendance>(http.post(`/workers/${workerId}/check-in`, coords ?? {})),
  checkOut: (workerId: string) => data<Attendance>(http.post(`/workers/${workerId}/check-out`)),
  confirm: (workerId: string, body: { status: string; notes?: string }) =>
    data<Attendance>(http.put(`/workers/${workerId}/attendance`, body)),
}

export const financeApi = {
  payments: (q: Query = {}) => data<Paged<Payment>>(http.get('/payments', { params: clean(q) })),
  report: (q: Query = {}) => data<Report>(http.get('/finance/report', { params: clean(q) })),
  register: (body: { worker_id: string; amount_cents: number; method?: string; due_date?: string; notes?: string; paid?: boolean }) =>
    data<Payment>(http.post('/payments', body)),
  pay: (id: string, method = '') => data<Payment>(http.post(`/payments/${id}/pay`, { method })),
  cancel: (id: string, reason: string) => data(http.post(`/payments/${id}/cancel`, { reason })),
}

export const reviewsApi = {
  create: (body: { worker_id: string; rating: number; comment: string }) => data<Review>(http.post('/reviews', body)),
  forUser: (userId: string, q: Query = {}) => data<Paged<Review>>(http.get(`/users/${userId}/reviews`, { params: clean(q) })),
  pending: () => data<PendingReview[]>(http.get('/me/pending-reviews')),
}

export const platformApi = {
  dashboard: () => data<Dashboard>(http.get('/dashboard')),
  notifications: (q: Query = {}) => data<Paged<NotificationItem>>(http.get('/notifications', { params: clean(q) })),
  unreadCount: () => data<{ unread: number }>(http.get('/notifications/unread-count')),
  streamTicket: () => data<{ ticket: string }>(http.post('/notifications/stream-ticket')),
  markRead: (body: { ids?: string[]; all?: boolean }) => data(http.post('/notifications/read', body)),
  users: (q: Query = {}) => data<Paged<User>>(http.get('/admin/users', { params: clean(q) })),
  setUserStatus: (id: string, status: 'active' | 'suspended', reason: string) =>
    data<User>(http.post(`/admin/users/${id}/status`, { status, reason })),
}
