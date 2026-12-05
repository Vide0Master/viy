import assert from 'node:assert/strict'
import { test } from 'node:test'
import { bindCommand, differs, newStatus, parseNotes, passwordMayTravel, screen } from './rules.ts'

// "/" is what a guest sees, signed in or not; the password form and the controls exist only at "/admin".
test('which screen an address shows', () => {
  const guest = { loggedIn: false, needsSetup: false }
  const admin = { loggedIn: true, needsSetup: false }
  const fresh = { loggedIn: false, needsSetup: true }
  assert.deepEqual([undefined, guest, admin, fresh].map((s) => screen('/', s)), ['public', 'public', 'public', 'toAdmin'])
  assert.deepEqual([undefined, guest, admin, fresh].map((s) => screen('/admin', s)), ['wait', 'login', 'admin', 'login'])
})

// A new status is checked first. If its starting condition could hold by itself,
// saving it with just a name would hide "Down" on every check.
test('the new status form cannot be saved without choosing a condition', () => {
  assert.equal(newStatus.condition.kind, 'code')
  assert.ok(!newStatus.condition.codes)
})

// The server can be fooled by a proxy that rewrites Host; the browser knows where it is.
test('a password is asked for only over HTTPS or on this machine', () => {
  for (const [protocol, hostname] of [['https:', 'viy.example.com'], ['http:', 'localhost'], ['http:', '127.0.0.1'], ['http:', '[::1]']])
    assert.equal(passwordMayTravel({ protocol, hostname }), true, hostname)
  for (const hostname of ['viy.example.com', '192.168.1.5', '127.example.com', 'localhost.example.com', '[2001:db8::1]'])
    assert.equal(passwordMayTravel({ protocol: 'http:', hostname }), false, hostname)
})

// In a group, Telegram's privacy mode may keep a plain /command from the bot; a named one always arrives.
test('the binding command names the bot', () => {
  assert.equal(bindCommand('viy_bot', 'ABCD2345'), '/bind@viy_bot ABCD2345')
})

// Release notes come from GitHub: only headings, items and bold are understood, the rest stays literal text.
test('release notes become blocks of plain text', () => {
  const blocks = parseNotes(['## 0.1.1 — d', '', '### Fixes\r', '- **agent:** A <img src=x> [l](javascript:1)', 'text **a'].join('\n'))
  assert.deepEqual(blocks.map((b) => b.kind), ['heading', 'heading', 'item', 'text'])
  assert.deepEqual(blocks[2].parts, [{ bold: true, text: 'agent:' }, { bold: false, text: ' A <img src=x> [l](javascript:1)' }])
  assert.deepEqual(blocks[3].parts, [{ bold: false, text: 'text **a' }])
})

test('an agent version is marked only when it is known and differs from the aggregator', () => {
  assert.equal(differs('', '0.1.0'), false)
  assert.equal(differs('0.1.0', '0.1.0'), false)
  assert.equal(differs('0.0.9', '0.1.0'), true)
})
