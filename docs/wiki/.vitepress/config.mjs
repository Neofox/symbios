import { fileURLToPath } from 'node:url'
import { refreshReference, sourceLinks, watchReference } from './reference.mjs'

const root = fileURLToPath(new URL('../../../', import.meta.url))
const three = root + 'apps/web/node_modules/three/'
const pages = [
  ['Overview', '/'], ['Project roadmap', '/roadmap'], ['Architecture', '/architecture'],
  ['World Lab', '/lab'], ['Simulation replay', '/simulation'], ['3D models', '/models'], ['Actions', '/actions'],
  ['Materials', '/materials'], ['Recipes', '/recipes'], ['World settings', '/world']
]
refreshReference(root)

export default {
  title: 'Symbios',
  head: [['link', { rel: 'icon', href: '/island.svg', type: 'image/svg+xml' }]],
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
    nav: [{ text: 'World Lab', link: '/lab' }, { text: 'Roadmap', link: '/roadmap' }, { text: 'Model gallery', link: '/models' }],
    sidebar: [{ text: 'Field guide', items: pages.slice(0, 6).map(([text,link]) => ({ text, link })) },
      { text: 'Island reference', items: pages.slice(6).map(([text,link]) => ({ text, link })) }],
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
