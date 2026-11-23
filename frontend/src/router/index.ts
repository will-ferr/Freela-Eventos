import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import AppLayout from '@/layouts/AppLayout.vue'
import { useAuthStore, type Role } from '@/stores/auth'

declare module 'vue-router' {
  interface RouteMeta {
    title?: string
    public?: boolean
    roles?: Role[]
  }
}

const F: Role[] = ['freelancer']
const C: Role[] = ['contractor']
const CA: Role[] = ['contractor', 'admin']
const A: Role[] = ['admin']

const page = (path: string, name: string, load: () => Promise<unknown>, title: string, roles?: Role[]): RouteRecordRaw => ({
  path,
  name,
  component: load as never,
  meta: { title, roles },
})

export const routes: RouteRecordRaw[] = [
  { path: '/entrar', name: 'login', component: () => import('@/pages/auth/LoginPage.vue'), meta: { title: 'Entrar', public: true } },
  { path: '/cadastro', name: 'register', component: () => import('@/pages/auth/RegisterPage.vue'), meta: { title: 'Criar conta', public: true } },
  { path: '/esqueci-senha', name: 'forgot-password', component: () => import('@/pages/auth/ForgotPasswordPage.vue'), meta: { title: 'Esqueci minha senha', public: true } },
  { path: '/redefinir-senha', name: 'reset-password', component: () => import('@/pages/auth/ResetPasswordPage.vue'), meta: { title: 'Nova senha', public: true } },
  { path: '/verificar-email', name: 'verify-email', component: () => import('@/pages/auth/VerifyEmailPage.vue'), meta: { title: 'Confirmar e-mail', public: true } },
  {
    path: '/',
    component: AppLayout,
    children: [
      page('', 'dashboard', () => import('@/pages/DashboardPage.vue'), 'Painel'),
      page('conta', 'account', () => import('@/pages/AccountPage.vue'), 'Minha conta'),
      page('notificacoes', 'notifications', () => import('@/pages/NotificationsPage.vue'), 'Notificações'),
      page('agenda', 'schedule', () => import('@/pages/SchedulePage.vue'), 'Agenda', ['freelancer', 'contractor']),
      page('financeiro', 'finance', () => import('@/pages/FinancePage.vue'), 'Financeiro'),
      page('avaliacoes', 'reviews', () => import('@/pages/ReviewsPage.vue'), 'Avaliações', ['freelancer', 'contractor']),
      // freelancer
      page('oportunidades', 'opportunities', () => import('@/pages/freelancer/OpportunitiesPage.vue'), 'Oportunidades', F),
      page('oportunidades/:id', 'opportunity', () => import('@/pages/freelancer/OpportunityDetailPage.vue'), 'Vaga', F),
      page('candidaturas', 'my-applications', () => import('@/pages/freelancer/MyApplicationsPage.vue'), 'Minhas candidaturas', F),
      page('perfil-profissional', 'professional', () => import('@/pages/freelancer/ProfessionalPage.vue'), 'Perfil profissional', F),
      // contratante
      page('estabelecimentos', 'establishments', () => import('@/pages/contractor/EstablishmentsPage.vue'), 'Estabelecimentos', C),
      page('eventos', 'events', () => import('@/pages/contractor/EventsPage.vue'), 'Eventos e vagas', CA),
      page('eventos/:id', 'event', () => import('@/pages/contractor/EventDetailPage.vue'), 'Evento', CA),
      page('vagas/:id/candidatos', 'candidates', () => import('@/pages/contractor/CandidatesPage.vue'), 'Candidatos', CA),
      page('freelancers/:id', 'freelancer', () => import('@/pages/contractor/FreelancerProfilePage.vue'), 'Perfil do profissional', CA),
      // admin
      page('admin/usuarios', 'admin-users', () => import('@/pages/admin/UsersPage.vue'), 'Usuários', A),
      page('admin/categorias', 'admin-categories', () => import('@/pages/admin/CategoriesPage.vue'), 'Categorias', A),
      page('status', 'system-status', () => import('@/pages/SystemStatusPage.vue'), 'Status do sistema', A),
    ],
  },
  { path: '/:pathMatch(.*)*', name: 'not-found', component: () => import('@/pages/NotFoundPage.vue'), meta: { title: 'Página não encontrada', public: true } },
]

export const router = createRouter({ history: createWebHistory(), routes, scrollBehavior: () => ({ top: 0 }) })

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  await auth.restore()
  if (to.meta.public) {
    return auth.isAuthenticated && (to.name === 'login' || to.name === 'register') ? { name: 'dashboard' } : true
  }
  if (!auth.isAuthenticated) {
    return { name: 'login', query: to.fullPath !== '/' ? { next: to.fullPath } : {} }
  }
  // RBAC no front é conveniência de navegação; a proteção real está na API.
  if (to.meta.roles && auth.role && !to.meta.roles.includes(auth.role)) {
    return { name: 'dashboard' }
  }
  return true
})

router.afterEach((to) => {
  document.title = to.meta.title ? `${to.meta.title} · WorkEvent` : 'WorkEvent'
})
