// Orçamento de performance do bundle (rodado no CI após o build).
//
// Mede o que o navegador baixa para abrir o app (index.html + JS/CSS iniciais) e
// o maior pedaço carregado sob demanda por rota, comprimidos com gzip — é o que
// trafega na rede. Falha se algum limite for ultrapassado.
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

const BUDGET_KB = {
  initialJs: 110, // JS necessário para a primeira tela (entrada + imports estáticos)
  initialCss: 15,
  largestRouteChunk: 25, // maior página carregada sob demanda
}

const dist = fileURLToPath(new URL('../dist/', import.meta.url))
const assets = join(dist, 'assets')
const gz = (file) => gzipSync(readFileSync(file)).length / 1024
const html = readFileSync(join(dist, 'index.html'), 'utf8')

// Arquivos referenciados no index.html (entrada + modulepreload) = carga inicial.
const initial = new Set([...html.matchAll(/assets\/([\w.-]+\.(?:js|css))/g)].map((m) => m[1]))
const all = readdirSync(assets)
const sum = (files) => files.reduce((n, f) => n + gz(join(assets, f)), 0)

const initialJs = sum([...initial].filter((f) => f.endsWith('.js')))
const initialCss = sum([...initial].filter((f) => f.endsWith('.css')))
const lazy = all.filter((f) => f.endsWith('.js') && !initial.has(f)).map((f) => ({ f, kb: gz(join(assets, f)) }))
const largest = lazy.sort((a, b) => b.kb - a.kb)[0] ?? { f: '-', kb: 0 }

const rows = [
  ['JS inicial', initialJs, BUDGET_KB.initialJs],
  ['CSS inicial', initialCss, BUDGET_KB.initialCss],
  [`Maior página sob demanda (${largest.f})`, largest.kb, BUDGET_KB.largestRouteChunk],
]
let failed = false
for (const [name, kb, max] of rows) {
  const ok = kb <= max
  failed ||= !ok
  console.log(`${ok ? '✓' : '✗'} ${name}: ${kb.toFixed(1)} KB gzip (limite ${max} KB)`)
}
console.log(`  ${lazy.length} pedaços carregados sob demanda; top 3: ${lazy.slice(0, 3).map((x) => `${x.f} ${x.kb.toFixed(1)}KB`).join(', ')}`)
if (failed) {
  console.error('\nOrçamento de performance estourado. Use import() dinâmico ou remova dependências pesadas.')
  process.exit(1)
}
