import assert from 'node:assert/strict'
import { test } from 'node:test'
import { bindCommand, newStatus, passwordMayTravel } from './rules.ts'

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
