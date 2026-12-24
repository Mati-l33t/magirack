// Collects the licenses of everything that ends up in the program and writes them to web/public/licenses.txt.
// Usage: node deploy/licenses.mjs, after "npm ci" in web/. It needs Go as well.
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { pathToFileURL } from 'node:url'

const root = join(import.meta.dirname, '..')
const web = join(root, 'web')
// These packages are published without the text of their MIT license. The holders are from their repositories.
const HOLDERS = { '@react-three/fiber': 'Copyright (c) 2019-2025 Poimandres', maath: 'Copyright (c) 2026 Isaac Mason' }
const LICENSE_FILE = /^(licen[cs]e|copying|notice)/i

const read = (path) => readFileSync(path, 'utf8').replaceAll('\r\n', '\n').trim()
const licenseTexts = (folder) =>
  readdirSync(folder, { withFileTypes: true })
    .filter((entry) => entry.isFile() && LICENSE_FILE.test(entry.name))
    .map(({ name }) => read(join(folder, name)))

const mit = (holder) => `MIT License

${holder}

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.`

/** Folders of the packages whose code or fonts the browser app contains. */
async function browserPackages() {
  const { build } = await import(pathToFileURL(createRequire(join(web, 'package.json')).resolve('vite')))
  const folders = new Set()
  const add = (file) => {
    const path = file.replace(/^\0/, '').split('?')[0]
    const match = /^(.*\/node_modules\/(?:@[^/]+\/)?[^/]+)\//.exec(path)
    if (match && existsSync(join(match[1], 'package.json'))) folders.add(match[1])
  }
  const collect = {
    name: 'collect-packages',
    generateBundle: (_, bundle) => {
      for (const file of Object.values(bundle)) {
        for (const name of file.type === 'chunk' ? file.moduleIds : file.originalFileNames.map((name) => join(web, name))) add(name)
      }
    },
  }
  process.chdir(web)
  await build({ root: web, logLevel: 'error', plugins: [collect], build: { write: false } })
  return [...folders]
}

function describePackage(folder) {
  const { name, version, license, homepage, repository } = JSON.parse(read(join(folder, 'package.json')))
  const source = homepage ?? (typeof repository === 'string' ? repository : repository?.url) ?? ''
  const texts = licenseTexts(folder)
  if (texts.length === 0 && license === 'MIT' && HOLDERS[name]) texts.push(mit(HOLDERS[name]))
  // noVNC only refers to the text of its license.
  if (name === '@novnc/novnc') {
    texts.push(`The source code of this version: https://github.com/novnc/noVNC/tree/v${version}`)
    const full = join(folder, 'docs')
    if (existsSync(full)) texts.push(...readdirSync(full).filter((file) => /^LICENSE\.MPL/.test(file)).map((file) => read(join(full, file))))
  }
  return { name, version, license: license ?? '', source: source.replace(/^git\+/, '').replace(/\.git$/, ''), texts }
}

function goModules() {
  const format = '{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}'
  const go = (...options) => execFileSync('go', options, { cwd: root, encoding: 'utf8' }).trim()
  // With -e it also works before the web app was built for the first time.
  const modules = [...new Set(go('list', '-e', '-deps', '-f', format, './cmd/magirack').split('\n').filter(Boolean))].sort()
  const [version, folder] = go('env', 'GOVERSION', 'GOROOT').split('\n')
  return [
    { name: 'Go', version: version.replace(/^go/, ''), license: '', source: 'https://go.dev', texts: licenseTexts(folder) },
    ...modules.map((line) => {
      const [name, version, folder] = line.split('\t')
      return { name, version, license: '', source: `https://pkg.go.dev/${name}`, texts: licenseTexts(folder) }
    }),
  ]
}

const packages = (await browserPackages()).map(describePackage).sort((a, b) => a.name.localeCompare(b.name, 'en') || a.version.localeCompare(b.version, 'en'))
const all = [...packages, ...goModules()]
const silent = all.filter(({ texts }) => texts.length === 0).map(({ name, license }) => `${name} (${license || 'unknown'})`)
if (silent.length > 0) throw new Error(`no license text found: ${silent.join(', ')}`)
const line = '='.repeat(80)
const sections = all.map(({ name, version, license, source, texts }) =>
  [line, [name, version, license && `(${license})`].filter(Boolean).join(' '), source, line, '', texts.join('\n\n')].join('\n'),
)
const introduction = 'MagiRack contains software and fonts by other people. These are their licenses.'
writeFileSync(join(web, 'public/licenses.txt'), [introduction, ...sections].join('\n\n') + '\n')
console.log(`${all.length} licenses written`)
