// Contratos da API de negócio (ver /api/v1/docs).

export interface Paged<T> {
  items: T[]
  total: number
  limit: number
  offset: number
}

export interface User {
  id: string
  email: string
  name: string
  phone?: string
  role: 'admin' | 'contractor' | 'freelancer'
  status: 'active' | 'suspended'
  email_verified: boolean
  mfa_enabled: boolean
  last_login_at?: string
  created_at: string
}

export interface FreelancerProfile {
  bio: string
  city: string
  state: string
  photo_url: string
  rating_avg: number
  rating_count: number
}

export interface ContractorProfile {
  company_name: string
  document: string
  city: string
  state: string
  rating_avg: number
  rating_count: number
}

export interface Me {
  user: User
  freelancer?: FreelancerProfile
  contractor?: ContractorProfile
  recovery_codes_left: number
}

export interface Category {
  id: string
  name: string
  slug: string
  description: string
  is_active: boolean
}

export interface Skill {
  category_id: string
  years_experience: number
}

export interface Experience {
  id: string
  title: string
  company: string
  description: string
  start_date: string
  end_date?: string
}

export interface AvailabilitySlot {
  weekday: number
  start_time: string
  end_time: string
}

export interface Professional {
  skills: Skill[]
  experiences: Experience[]
  availability: AvailabilitySlot[]
}

export interface FreelancerPublic {
  id: string
  name: string
  email?: string
  phone?: string
  profile: FreelancerProfile
  professional: Professional
}

export interface Establishment {
  id: string
  name: string
  kind: string
  kind_label: string
  phone: string
  street: string
  number: string
  district: string
  city: string
  state: string
  zip_code: string
  latitude: number | null
  longitude: number | null
  created_at: string
}

export type EventStatus = 'scheduled' | 'in_progress' | 'completed' | 'cancelled'

export interface EventItem {
  id: string
  establishment_id: string
  name: string
  description: string
  starts_at: string
  ends_at: string
  status: EventStatus
  cancel_reason?: string
  created_at: string
}

/** Evento na listagem, com o resumo da equipe. */
export interface EventListItem extends EventItem {
  establishment_name: string
  slots: number
  filled_slots: number
  pending_applications: number
}

export type OpportunityStatus = 'open' | 'under_review' | 'filled' | 'in_progress' | 'completed' | 'cancelled'
export type PayType = 'hourly' | 'daily' | 'fixed'

export interface Opportunity {
  id: string
  event_id: string
  event_name: string
  establishment_id: string
  establishment_name: string
  address: string
  city: string
  state: string
  category_id: string
  category_name: string
  title: string
  description: string
  requirements: string
  additional_info: string
  slots: number
  filled_slots: number
  pending_applications: number
  pay_amount_cents: number
  pay_type: PayType
  estimated_pay_cents: number
  starts_at: string
  ends_at: string
  application_deadline: string
  status: OpportunityStatus
  cancel_reason?: string
}

export type ApplicationStatus = 'pending' | 'approved' | 'rejected' | 'withdrawn' | 'cancelled'

export interface Application {
  id: string
  opportunity_id: string
  freelancer_id: string
  freelancer_name?: string
  freelancer_city?: string
  freelancer_rating: number
  freelancer_reviews: number
  opportunity_title?: string
  event_name?: string
  starts_at?: string
  ends_at?: string
  opportunity_status?: OpportunityStatus
  status: ApplicationStatus
  message: string
  decision_note?: string
  decided_at?: string
  created_at: string
}

export type WorkerStatus = 'confirmed' | 'completed' | 'no_show' | 'cancelled'
export type AttendanceStatus = 'pending' | 'present' | 'late' | 'absent'

export interface ScheduleItem {
  worker_id: string
  worker_status: WorkerStatus
  freelancer_id: string
  freelancer_name: string
  opportunity_id: string
  opportunity_title: string
  category_name: string
  event_id: string
  event_name: string
  event_status: EventStatus
  establishment_id: string
  establishment_name: string
  city: string
  starts_at: string
  ends_at: string
  pay_amount_cents: number
  pay_type: PayType
  estimated_pay_cents: number
  attendance_status: AttendanceStatus
  check_in_at: string | null
  check_out_at: string | null
  late_minutes: number
}

export interface Attendance {
  status: AttendanceStatus
  check_in_at: string | null
  check_out_at: string | null
  late_minutes: number
  method: string
  confirmed_at: string | null
  notes: string
}

export type PaymentStatus = 'pending' | 'paid' | 'cancelled'

export interface Payment {
  id: string
  worker_id: string
  amount_cents: number
  status: PaymentStatus
  method: string
  due_date?: string
  paid_at: string | null
  notes: string
  freelancer_id?: string
  freelancer_name?: string
  event_id?: string
  event_name?: string
  opportunity_title?: string
  work_starts_at?: string
  created_at: string
}

export interface GroupTotal {
  key: string
  label: string
  paid_cents: number
  pending_cents: number
}

export interface Report {
  paid_cents: number
  pending_cents: number
  paid_count: number
  pending_count: number
  by_event: GroupTotal[]
  by_month: GroupTotal[]
  by_freelancer?: GroupTotal[]
}

export interface Review {
  id: string
  worker_id: string
  reviewer_id: string
  reviewer_name?: string
  reviewee_id: string
  event_name?: string
  rating: number
  comment: string
  created_at: string
}

export interface PendingReview {
  worker_id: string
  event_name: string
  reviewee_id: string
  reviewee_name: string
  work_ended_at: string
}

export interface NotificationItem {
  id: string
  kind: string
  title: string
  body: string
  link: string
  read_at: string | null
  created_at: string
}

export interface FreelancerDashboard {
  role: 'freelancer'
  stats: {
    pending_applications: number
    completed_works: number
    earned_month_cents: number
    pending_cents: number
    availability_slots: number
    rating_avg: number
    rating_count: number
  }
  upcoming: ScheduleItem[]
}

export interface ContractorDashboard {
  role: 'contractor'
  stats: {
    active_events: number
    open_opportunities: number
    pending_applications: number
    hired_professionals: number
    spent_month_cents: number
    pending_cents: number
  }
  upcoming: ScheduleItem[]
}

export interface AdminDashboard {
  role: 'admin'
  stats: {
    freelancers: number
    contractors: number
    events: number
    completed_works: number
    paid_cents: number
    open_opportunities: number
  }
  growth: { month: string; freelancers: number; contractors: number; works: number; paid_cents: number }[]
}

export type Dashboard = FreelancerDashboard | ContractorDashboard | AdminDashboard
