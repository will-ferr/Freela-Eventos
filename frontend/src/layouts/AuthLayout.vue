<script setup lang="ts">
import { BadgeCheck, CalendarCheck, Zap } from 'lucide-vue-next'
import BrandLogo from '@/components/navigation/BrandLogo.vue'

/**
 * Telas de acesso: à esquerda (desktop) a proposta do produto, à direita o
 * formulário. No celular, só o formulário — nada empurra o campo para baixo.
 */
defineProps<{ wide?: boolean }>()

const points = [
  { icon: Zap, title: 'Vagas e candidaturas em minutos', text: 'Publique o turno, receba candidatos avaliados e aprove com um toque.' },
  { icon: CalendarCheck, title: 'Escala sem conflito de horário', text: 'Ninguém é escalado em dois lugares ao mesmo tempo — o sistema garante.' },
  { icon: BadgeCheck, title: 'Presença, pagamento e avaliação', text: 'Check-in no local, histórico financeiro e reputação dos dois lados.' },
]
</script>

<template>
  <div class="grid min-h-dvh lg:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)]">
    <!-- Painel da marca -->
    <section class="relative hidden overflow-hidden bg-sidebar p-12 text-white lg:flex lg:flex-col" aria-label="Sobre o WorkEvent">
      <!-- "luz de palco": dois focos âmbar desfocados -->
      <div class="pointer-events-none absolute -top-40 -left-24 size-[32rem] rounded-full bg-amber-500/25 blur-3xl" aria-hidden="true" />
      <div class="pointer-events-none absolute -right-32 bottom-0 size-[26rem] rounded-full bg-amber-300/10 blur-3xl" aria-hidden="true" />
      <div class="relative"><BrandLogo /></div>
      <div class="relative mt-auto max-w-md">
        <h2 class="text-3xl leading-tight font-semibold tracking-tight text-balance">
          A equipe certa para cada evento, <span class="text-amber-400">na hora certa.</span>
        </h2>
        <p class="mt-3 text-sm text-slate-300">
          Bares, casas noturnas, festivais e buffets encontram garçons, bartenders, seguranças e staff — e os
          profissionais encontram trabalho perto de casa.
        </p>
        <ul class="mt-8 space-y-5">
          <li v-for="p in points" :key="p.title" class="flex gap-3">
            <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-white/10 text-amber-400">
              <component :is="p.icon" class="size-4.5" aria-hidden="true" />
            </span>
            <div>
              <p class="text-sm font-semibold">{{ p.title }}</p>
              <p class="text-sm text-slate-400">{{ p.text }}</p>
            </div>
          </li>
        </ul>
      </div>
      <p class="relative mt-12 text-xs text-slate-500">© WorkEvent</p>
    </section>

    <!-- Formulário -->
    <main class="flex flex-col bg-bg px-4 py-8 sm:px-8">
      <div class="lg:hidden"><BrandLogo light /></div>
      <div class="flex flex-1 items-center justify-center py-8">
        <div class="w-full" :class="wide ? 'max-w-md' : 'max-w-sm'">
          <slot />
        </div>
      </div>
    </main>
  </div>
</template>
