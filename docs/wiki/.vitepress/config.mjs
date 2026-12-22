import { fileURLToPath } from 'node:url'
import { refreshReference, sourceLinks, watchReference } from './reference.mjs'

const site = process.env.WIKI_URL?.replace(/\/$/, '')
const base = site ? new URL(site).pathname.replace(/\/$/, '') + '/' : '/'
const root = fileURLToPath(new URL('../../../', import.meta.url))
const three = root + 'apps/web/node_modules/three/'
const guide = [['Overview', '/'], ['Roadmap', '/roadmap'], ['World Lab', '/lab'], ['Architecture', '/architecture']]
const workings = [['How a tick runs', '/how-it-works'], ['Time and weather', '/weather'], ['Water', '/water'], ['Soil and plants', '/plants'], ['Sheep and rabbits', '/animals'], ['The creature’s home', '/home']]
const reference = [['3D models', '/models'], ['Actions', '/actions'], ['Materials', '/materials'], ['Recipes', '/recipes'], ['World settings', '/world']]
const items = list => list.map(([text, link]) => ({ text, link }))
refreshReference(root)

export default {
  title: 'Symbios',
  base,
  head: [
    ['link', { rel: 'icon', href: base + 'island.svg', type: 'image/svg+xml' }],
    ...(site ? [
      ['meta', { property: 'og:image', content: site + '/symbios-social-preview.jpg' }],
      ['meta', { name: 'twitter:card', content: 'summary_large_image' }]
    ] : [])
  ],
  description: 'An illustrated field guide to Genesis Island and the systems that run it.',
  appearance: false,
  srcExclude: ['components/**', 'public/**', '.generated/**'],
  vite: {
    plugins: [{ name: 'symbios-wiki-inputs', configureServer(server) { watchReference(root, server) } }],
    esbuild: { tsconfigRaw: { compilerOptions: { target: 'esnext' } } },
    resolve: { alias: [
      { find: /^three$/, replacement: three + 'build/three.module.js' },
      { find: /^three\/addons\//, replacement: three + 'examples/jsm/' }
    ] },
    server: { fs: { allow: [root] } }
  },
  themeConfig: {
    siteTitle: 'Symbios / Field guide',
    search: { provider: 'local' },
    nav: [{ text: 'How it works', link: '/how-it-works' }, { text: 'World Lab', link: '/lab' }, { text: 'Roadmap', link: '/roadmap' }, { text: 'Models', link: '/models' }],
    sidebar: [{ text: 'Field guide', items: items(guide.slice(0, 1)) },
      { text: 'How the world works', items: items(workings) },
      { text: 'The project', items: items(guide.slice(1)) },
      { text: 'Island reference', items: items(reference) }],
    outline: { level: 2, label: 'On this page' },
    docFooter: { prev: 'Previous', next: 'Next' }
  },
  markdown: {
    config(md) {
      md.core.ruler.before('normalize', 'island-reference', state => {
        state.src = state.src.replace(/<!-- sources:([^>]+) -->/g, (_, files) => sourceLinks(files.trim().split(/\s+/)))
      })
    }
  }
}
