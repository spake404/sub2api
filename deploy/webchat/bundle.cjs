const { resolve } = require('node:path')
const { createRequire } = require('node:module')
const { copyFileSync } = require('node:fs')
process.chdir(__dirname)
const ui = resolve('.work/ui')
// Resolve the same esbuild instance as the pinned WebUI Vite toolchain.
const vite = require.resolve('vite', { paths: [ui] })
const esbuild = createRequire(vite)('esbuild')
const base = {
  bundle: true,
  platform: 'browser',
  target: 'es2022',
  define: { 'import.meta.env.VITE_API_BASE_URL': '"/api/v1"' },
}
esbuild.buildSync({
  ...base,
  entryPoints: ['../../frontend/src/api/tokenRefresh.ts'],
  format: 'esm',
  outfile: 'ui/src/lib/siteRefresh.js',
})
copyFileSync('ui/src/lib/siteRefresh.js', resolve(ui, 'src/lib/siteRefresh.js'))
esbuild.buildSync({
  ...base,
  entryPoints: ['site/loader.js'],
  format: 'iife',
  outfile: 'original-bridge/loader.js',
})
