import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import test from 'node:test'
import { catalogs, languages, locale, resolveLocale, t } from '../src/i18n.js'

test('language preference takes precedence over browser regions', () => {
  assert.equal(resolveLocale('ja', ['en-GB']), 'ja')
  assert.equal(resolveLocale('unknown', ['it-IT', 'pt-BR']), 'pt')
  assert.equal(resolveLocale(null, ['zh-Hans-CN']), 'zh-CN')
  assert.equal(resolveLocale(null, ['it']), 'en-US')
})

test('all eight catalogs cover the same text and placeholders', () => {
  const source = catalogs['zh-CN']
  const tokens = text => text.match(/\{\w+\}/g)?.sort() ?? []
  assert.equal(Object.keys(languages).length, 8)
  for (const code of Object.keys(languages)) {
    assert.deepEqual(Object.keys(catalogs[code]).sort(), Object.keys(source).sort())
    for (const [key, text] of Object.entries(catalogs[code])) {
      assert.ok(text.trim(), code + ' ' + key)
      assert.deepEqual(tokens(text), tokens(key), code + ' ' + key)
    }
  }
  for (const file of readdirSync('src', { recursive: true }).filter(f => /\.(vue|js)$/.test(f))) {
    const contents = readFileSync('src/' + file, 'utf8')
    for (const [, key] of contents.matchAll(/\bt\('([^']+)'/g)) {
      assert.ok(Object.hasOwn(source, key), file + ' ' + key)
    }
  }
})

test('values stay literal and unknown errors pass through', () => {
  locale.value = 'zh-CN'
  assert.equal(t('你好，{name}', { name: '$&{name}' }), '你好，$&{name}')
  assert.equal(t('constructor'), 'constructor')
  assert.equal(t('Unexpected {name}'), 'Unexpected {name}')
})

test('server messages presented by the UI have translations', () => {
  for (const file of readdirSync('internal/httpapi').filter(f => f.endsWith('.go') && !f.endsWith('_test.go'))) {
    const contents = readFileSync('internal/httpapi/' + file, 'utf8')
    for (const [, error] of contents.matchAll(/writeError\(w, [^,]+, "([^"]+)"\)/g)) {
      assert.ok(Object.hasOwn(catalogs['zh-CN'], error), file + ' ' + error)
    }
  }
})
