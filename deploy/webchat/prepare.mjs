// Assemble an isolated Open WebUI source tree. Never patch a live checkout in place.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { cpSync, existsSync, mkdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

process.chdir(fileURLToPath(new URL('.', import.meta.url)))
const workspace = resolve('.work')
const ui = resolve(workspace, 'ui')
const source = resolve(process.argv[2] || '.work/open-webui.tar.gz')
const digest = '5647be9c1a124372553ba6347dcec6ec36fbfcf64ca0df168b99a7207dbdfad0'
if (existsSync(ui)) throw new Error('请先移走 .work/ui，脚本不会覆盖已修改的源码')
if (createHash('sha256').update(readFileSync(source)).digest('hex') !== digest) {
  throw new Error('Open WebUI v0.13.5 源码包校验失败，请核对来源')
}
mkdirSync(ui, { recursive: true })
execFileSync('tar', ['-xzf', '-', '--strip-components=1', '-C', '.work/ui'], { input: readFileSync(source) })
const args = ['apply', '--unidiff-zero', '--whitespace=nowarn', 'open-webui-0.13.5.patch']
args.splice(1, 0, '-p1', '--directory=.work/ui')
for (const check of [true, false]) {
  execFileSync('git', check ? [...args.slice(0, -1), '--check', args.at(-1)] : args, { stdio: 'inherit' })
}
cpSync('ui', ui, { recursive: true })
for (const file of ['test-ui.mjs', 'tests']) cpSync(file, resolve(workspace, file), { recursive: true })
