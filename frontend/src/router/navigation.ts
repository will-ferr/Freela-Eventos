import type { Component } from 'vue'
import {
  Activity,
  BadgeDollarSign,
  BriefcaseBusiness,
  Building2,
  CalendarDays,
  ClipboardList,
  LayoutDashboard,
  ListChecks,
  Search,
  Star,
  Tags,
  UserRound,
  Users,
} from 'lucide-vue-next'
import type { Role } from '@/stores/auth'

export interface NavItem {
  label: string
  to: string
  icon: Component
  roles: Role[]
  section: 'main' | 'manage' | 'account'
  /** Rótulo curto para a barra inferior do celular. */
  short?: string
}

/** Itens da sidebar por perfil. Só entram telas que existem — nada de links mortos. */
export const navigation: NavItem[] = [
  { label: 'Painel', short: 'Início', to: '/', icon: LayoutDashboard, roles: ['admin', 'contractor', 'freelancer'], section: 'main' },
  // freelancer
  { label: 'Oportunidades', short: 'Vagas', to: '/oportunidades', icon: Search, roles: ['freelancer'], section: 'main' },
  { label: 'Candidaturas', to: '/candidaturas', icon: ListChecks, roles: ['freelancer'], section: 'main' },
  { label: 'Agenda', to: '/agenda', icon: CalendarDays, roles: ['freelancer', 'contractor'], section: 'main' },
  { label: 'Perfil profissional', short: 'Perfil', to: '/perfil-profissional', icon: UserRound, roles: ['freelancer'], section: 'account' },
  // contratante
  { label: 'Estabelecimentos', short: 'Locais', to: '/estabelecimentos', icon: Building2, roles: ['contractor'], section: 'manage' },
  { label: 'Eventos e vagas', short: 'Eventos', to: '/eventos', icon: BriefcaseBusiness, roles: ['contractor', 'admin'], section: 'main' },
  // comuns
  { label: 'Financeiro', to: '/financeiro', icon: BadgeDollarSign, roles: ['freelancer', 'contractor', 'admin'], section: 'manage' },
  { label: 'Avaliações', to: '/avaliacoes', icon: Star, roles: ['freelancer', 'contractor'], section: 'manage' },
  // admin
  { label: 'Usuários', to: '/admin/usuarios', icon: Users, roles: ['admin'], section: 'main' },
  { label: 'Categorias', to: '/admin/categorias', icon: Tags, roles: ['admin'], section: 'manage' },
  { label: 'Status do sistema', short: 'Status', to: '/status', icon: Activity, roles: ['admin'], section: 'manage' },
  { label: 'Minha conta', short: 'Conta', to: '/conta', icon: ClipboardList, roles: ['admin', 'contractor', 'freelancer'], section: 'account' },
]

export const navigationFor = (role: Role | null) => (role ? navigation.filter((i) => i.roles.includes(role)) : [])

export const SECTION_LABEL: Record<NavItem['section'], string> = { main: 'Trabalho', manage: 'Gestão', account: 'Conta' }

/** Abas da barra inferior no celular: o que cada perfil usa várias vezes por dia. */
const TABS: Record<Role, string[]> = {
  freelancer: ['/', '/oportunidades', '/agenda', '/candidaturas'],
  contractor: ['/', '/eventos', '/agenda', '/financeiro'],
  admin: ['/', '/admin/usuarios', '/eventos', '/financeiro'],
}

export const mobileTabsFor = (role: Role | null) =>
  role ? TABS[role].map((to) => navigation.find((i) => i.to === to)!).filter(Boolean) : []
