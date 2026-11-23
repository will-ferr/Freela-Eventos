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
}

/** Itens da sidebar por perfil. Só entram telas que existem — nada de links mortos. */
export const navigation: NavItem[] = [
  { label: 'Painel', to: '/', icon: LayoutDashboard, roles: ['admin', 'contractor', 'freelancer'] },
  // freelancer
  { label: 'Oportunidades', to: '/oportunidades', icon: Search, roles: ['freelancer'] },
  { label: 'Candidaturas', to: '/candidaturas', icon: ListChecks, roles: ['freelancer'] },
  { label: 'Agenda', to: '/agenda', icon: CalendarDays, roles: ['freelancer', 'contractor'] },
  { label: 'Perfil profissional', to: '/perfil-profissional', icon: UserRound, roles: ['freelancer'] },
  // contratante
  { label: 'Estabelecimentos', to: '/estabelecimentos', icon: Building2, roles: ['contractor'] },
  { label: 'Eventos e vagas', to: '/eventos', icon: BriefcaseBusiness, roles: ['contractor', 'admin'] },
  // comuns
  { label: 'Financeiro', to: '/financeiro', icon: BadgeDollarSign, roles: ['freelancer', 'contractor', 'admin'] },
  { label: 'Avaliações', to: '/avaliacoes', icon: Star, roles: ['freelancer', 'contractor'] },
  // admin
  { label: 'Usuários', to: '/admin/usuarios', icon: Users, roles: ['admin'] },
  { label: 'Categorias', to: '/admin/categorias', icon: Tags, roles: ['admin'] },
  { label: 'Status do sistema', to: '/status', icon: Activity, roles: ['admin'] },
  { label: 'Minha conta', to: '/conta', icon: ClipboardList, roles: ['admin', 'contractor', 'freelancer'] },
]

export const navigationFor = (role: Role | null) => (role ? navigation.filter((i) => i.roles.includes(role)) : [])
