import { describe, expect, it } from 'vitest'
import { fmtShift, fromLocalInput, hoursBetween, money, payLabel, reaisToCents, toLocalInput } from './labels'

describe('labels', () => {
  it('formata dinheiro em reais a partir de centavos', () => {
    expect(money(15000).replace(/\s/g, ' ')).toBe('R$ 150,00')
    expect(payLabel(2500, 'hourly').replace(/\s/g, ' ')).toBe('R$ 25,00 por hora')
  })

  it('converte valor digitado em reais para centavos', () => {
    expect(reaisToCents('25,50')).toBe(2550)
    expect(reaisToCents('1.200,00')).toBe(120000)
    expect(reaisToCents('abc')).toBe(0)
  })

  it('indica turno que termina no dia seguinte', () => {
    const start = new Date(2026, 11, 4, 22, 0).toISOString()
    const end = new Date(2026, 11, 5, 4, 0).toISOString()
    expect(fmtShift(start, end)).toContain('22:00–04:00 (+1)')
    expect(hoursBetween(start, end)).toBe(6)
  })

  it('ida e volta do datetime-local preserva o instante', () => {
    const iso = new Date(2026, 11, 4, 22, 30).toISOString()
    expect(fromLocalInput(toLocalInput(iso))).toBe(iso)
    expect(toLocalInput(null)).toBe('')
  })
})
