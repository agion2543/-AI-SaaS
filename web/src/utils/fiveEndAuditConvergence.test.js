import test from 'node:test'; import assert from 'node:assert'; import fs from 'node:fs'
test('global PC panels use 12px no-shadow UI V1', () => {
  const s = fs.readFileSync(new URL('../styles/main.css', import.meta.url), 'utf8')
  assert.ok(!/border-radius: (1[3-9]|2[0-9])px/.test(s), 'oversized global panel radius')
  for (const sel of ['.page-card', '.stat-card']) {
    const block = s.match(new RegExp('\\' + sel + ' \\{[^}]*\\}'))?.[0] || ''
    assert.ok(block.includes('border-radius: 12px'), sel + ' radius')
    assert.ok(block.includes('box-shadow: none'), sel + ' shadow')
  }
})
