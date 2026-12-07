import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const http = await readFile(new URL('../api/http.js', import.meta.url), 'utf8')

test('api base defaults to same-origin relative path, never localhost', () => {
  assert.ok(http.includes("baseURL: import.meta.env.VITE_API_BASE || '/api/v1'"))
  assert.doesNotMatch(http, /localhost:8080/)
})
