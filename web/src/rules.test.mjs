import assert from 'node:assert/strict'
import { test } from 'node:test'
import { toggleTag, spread, bySeverity, severity, issueText, transitionKind, tabDirection, same, tabOf, envOf, captionColor, spanUptime, dayWorst, duration, lift, dayUptime, named, contrast, darkPage, outputSize, themeColors, flat, moveService, placeOf, reordered, adminPlace, pending, words, fromLocalInput, toLocalInput, bindCommand, buildOf, compareUrl, daySpans, hexToHsl, hslToHex, monthDays, daysLeft, memorySize, groupByDay, differs, niceTop, segments, stepOf, newStatus, parseNotes, passwordMayTravel, readComparison, screen, timeTag, sortChecks, countChanges, shows, foldRepeats } from './rules.ts'

test('the way a move between tabs goes', () => {
  assert.equal(tabDirection('/admin/tags', '/admin/agents'), 1)
  assert.equal(tabDirection('/admin/settings', '/admin/services'), -1)
  assert.equal(tabDirection('/admin/agents', '/admin/agents/demo'), 0)
})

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

// The version carries what the build was made from; a program built by hand may carry nothing.
test('commit and branch of a build', () => {
  assert.deepEqual(buildOf('0.0.1-dev.68+2c14069fbb0c.dev'), { commit: '2c14069fbb0c', branch: 'dev' })
  assert.deepEqual(buildOf('0.1.1-dev.4+2c14069fbb0c.fix/a.b'), { commit: '2c14069fbb0c', branch: 'fix/a.b' })
  assert.deepEqual(buildOf('0.1.0+2c14069fbb0c'), { commit: '2c14069fbb0c', branch: 'release' })
  assert.deepEqual(['dev', '0.0.1-dev.68', '1+zz.dev'].map(buildOf), [null, null, null])
})

test('the address GitHub is asked at cannot be bent by a branch name', () => {
  assert.equal(compareUrl({ commit: 'abc1234', branch: 'fix/a?b#c' }), 'https://api.github.com/repos/Vide0Master/viy/compare/abc1234...fix/a%3Fb%23c')
})

test('what GitHub answered about newer commits', () => {
  const answer = {
    ahead_by: 2, behind_by: 0, html_url: 'https://github.com/Vide0Master/viy/compare/a...dev',
    commits: [{ commit: { message: ['feat: one', '', 'body'].join(String.fromCharCode(10)) } }, { commit: { message: 'fix: two' } }],
  }
  assert.deepEqual(readComparison(answer), { ahead: 2, behind: 0, subjects: ['fix: two', 'feat: one'], url: answer.html_url })
  const many = { ...answer, ahead_by: 30, commits: Array.from({ length: 30 }, (_, i) => ({ commit: { message: String(i) } })) }
  assert.equal(readComparison(many).subjects.length, 20)
  assert.equal(readComparison({ ...answer, html_url: 'javascript:alert(1)' }).url, '')
  assert.throws(() => readComparison({ message: 'Not Found' }))
})

test('the branch an agent was built on does not make it differ', () => {
  assert.equal(differs('0.0.1-dev.68+abc1234.dev', '0.0.1-dev.68+abc1234.release'), false)
  assert.equal(differs('0.0.1-dev.68+abc1234.dev', '0.0.1-dev.68+fff9999.dev'), true)
})

test('the unknown stretches of a day are filled in', () => {
  const p = (from, to, status = 3) => ({ from, to, status })
  assert.deepEqual(daySpans(), [])
  assert.deepEqual(daySpans([p(600, 700), p(900, 1000)]), [p(0, 600, 0), p(600, 700), p(700, 900, 0), p(900, 1000)])
})

// A gap is a stretch nobody measured; a line across it would invent values.
test('a graph line breaks at gaps', () => {
  const p = (t, n = 1) => ({ t, min: 1, avg: 1, max: 1, n, fails: n ? 0 : 1 })
  const parts = segments([p(0), p(10), p(20), p(80), p(90), p(100, 0), p(110)], 10)
  assert.deepEqual(parts.map((s) => s.map((x) => x.t)), [[0, 10, 20], [80, 90], [110]])
  assert.deepEqual(segments([], 10), [])
})

test('the top of a graph is a round number above the data', () => {
  assert.deepEqual([0, 0.4, 7, 42, 99, 100, 101, 1800].map(niceTop), [1, 1, 10, 50, 100, 100, 200, 2000])
})

test('the step of a graph is the usual distance between its points', () => {
  const at = (...ts) => ts.map((t) => ({ t }))
  assert.equal(stepOf(at(0, 60, 120, 600, 660)), 60)
  assert.equal(stepOf(at(5)), 0)
})

test('whole days left on a certificate', () => {
  const now = Date.parse('2026-12-06T12:00:00Z')
  assert.deepEqual(['2026-12-20T12:00:00Z', '2026-12-07T11:00:00Z', '2026-12-05T12:00:00Z'].map((at) => daysLeft(at, now)), [14, 0, -1])
})

test('memory is told in megabytes or gigabytes', () => {
  assert.deepEqual([0, 5 * 1024 ** 2, 1536 * 1024 ** 2].map(memorySize), ['0 MiB', '5 MiB', '1.5 GiB'])
})

test('events are listed under the day they happened, newest first', () => {
  const at = (day, hour) => new Date(2026, 11, day, hour).getTime()
  const days = groupByDay([{ at: at(6, 9) }, { at: at(6, 1) }, { at: at(4, 23) }])
  assert.deepEqual(days.map((d) => [new Date(d[0].at).getDate(), d.length]), [[6, 2], [4, 1]])
  assert.deepEqual(groupByDay([]), [])
})

test('a time field shows local time and reads it back', () => {
  const at = new Date(2026, 11, 6, 9, 5).getTime() / 1000
  assert.equal(toLocalInput(at), '2026-12-06T09:05')
  assert.equal(fromLocalInput('2026-12-06T09:05'), at)
  assert.deepEqual([toLocalInput(0), fromLocalInput('')], ['', 0])
})

test('container names are told apart by spaces, commas or lines', () => {
  assert.deepEqual(words(' db, web\n\ncache '), ['db', 'web', 'cache'])
  assert.deepEqual(words('  '), [])
})

test('settings are pending until the agent reports every one of them', () => {
  const s = { server: 'a:1', fingerprint: '', interval: 1, host: true, checks: true, docker: false, dockerExclude: [] }
  assert.equal(pending(s, { ...s, dockerExclude: [] }), false)
  assert.equal(pending(s, { ...s, dockerExclude: ['db'] }), true)
  assert.equal(pending(s, { ...s, server: 'b:1' }), true)
  assert.deepEqual([pending(null, s), pending(s, null)], [false, true])
})

test('which tab of the admin an address opens', () => {
  assert.deepEqual(adminPlace(undefined), { redirect: '/admin/services' })
  assert.deepEqual(adminPlace('nonsense'), { redirect: '/admin/services' })
  assert.deepEqual(adminPlace('statuses'), { tab: 'statuses', item: undefined })
  assert.deepEqual(adminPlace('Services', '4'), { tab: 'services', item: '4' })
  assert.deepEqual(adminPlace('issues'), { tab: 'issues', item: undefined })
  assert.deepEqual(adminPlace('agents', 'vmde1'), { tab: 'agents', item: 'vmde1' })
  // Only services and agents have pages of their own.
  assert.deepEqual(adminPlace('settings', 'x'), { redirect: '/admin/settings' })
})

test('dragging a service within a group and between groups', () => {
  const start = [{ group: 0, ids: [1] }, { group: 5, ids: [2, 3, 4] }, { group: 6, ids: [] }]
  const ids = (layout) => layout.map((s) => s.ids)
  assert.deepEqual(ids(moveService(start, 2, { service: 4 })), [[1], [3, 4, 2], []])
  assert.deepEqual(ids(moveService(start, 4, { service: 2 })), [[1], [4, 2, 3], []])
  assert.deepEqual(ids(moveService(start, 1, { service: 3 })), [[], [2, 1, 3, 4], []])
  assert.deepEqual(ids(moveService(start, 1, { service: 4 }, true)), [[], [2, 3, 4, 1], []])
  assert.deepEqual(ids(moveService(start, 1, { group: 6 })), [[], [2, 3, 4], [1]])
  // Over itself or the empty space of its own group: nothing to do.
  assert.equal(moveService(start, 3, { service: 3 }), start)
  assert.equal(moveService(start, 3, { group: 5 }), start)
  assert.equal(moveService(start, 99, { group: 6 }), start)
  const moved = moveService(start, 3, { group: 0 })
  assert.equal(placeOf(moved, 3), 0)
  assert.deepEqual(flat(moved), [1, 3, 2, 4])
})

test('dragging in a plain list', () => {
  assert.deepEqual(reordered([1, 2, 3], 3, 1), [3, 1, 2])
  assert.deepEqual(reordered([1, 2, 3], 1, 3), [2, 3, 1])
  const same = [1, 2]
  assert.equal(reordered(same, 2, 2), same)
  assert.equal(reordered(same, 2, 9), same)
})

test('an accent stays readable in both themes', () => {
  for (const chosen of ['', '#1447e6', '#ffeb3b', '#000000', '#ffffff', '#7a0026']) {
    for (const dark of [false, true]) {
      const c = themeColors(chosen, dark)
      const page = dark ? darkPage : '#ffffff'
      assert.ok(contrast(c.on, c.accent) >= 4.5, `text on ${chosen} ${dark}: ${c.on} on ${c.accent}`)
      assert.ok(contrast(c.ink, page) >= 4.5, `ink of ${chosen} ${dark}: ${c.ink}`)
      if (dark) assert.ok(contrast(c.accent, page) >= 3, `button ${chosen} on the dark page: ${c.accent}`)
    }
  }
  // A colour that already reads well in the light theme is left as chosen.
  assert.equal(themeColors('#7a0026', false).accent, '#7a0026')
})

test('a cut picture is never larger than allowed and keeps its shape', () => {
  assert.deepEqual(outputSize(6000, 1500, 2560), { width: 2560, height: 640 })
  assert.deepEqual(outputSize(300, 300, 1024), { width: 300, height: 300 })
  assert.deepEqual(outputSize(900, 3000, 1024), { width: 307, height: 1024 })
  assert.deepEqual(outputSize(24, 24, 1024, true), { width: 1024, height: 1024 })
})

test('a name in the language of the page', () => {
  const s = { name: 'Shop', translations: { ru: 'Магазин' } }
  assert.equal(named(s, 'ru'), 'Магазин')
  assert.equal(named(s, 'uk'), 'Shop')
  assert.equal(named({ name: 'Shop' }, 'ru'), 'Shop')
})

test('the uptime of one day', () => {
  assert.equal(dayUptime({ date: '', up: 6, degraded: 6, down: 4 }), 75)
  assert.equal(dayUptime({ date: '', up: 0, degraded: 0, down: 0 }), null)
})

test('a colour survives the trip through hue, saturation and lightness', () => {
  assert.deepEqual(hexToHsl('#ff0000'), [0, 100, 50])
  assert.deepEqual(hexToHsl('#808080'), [0, 0, 50])
  for (const hex of ['#ff0000', '#00ff00', '#0000ff', '#ffffff', '#000000']) assert.equal(hslToHex(...hexToHsl(hex)), hex)
})

test('a month of the calendar starts on Monday', () => {
  // 1 December 2026 is a Tuesday; February 2027 starts on a Monday and has 28 days.
  assert.deepEqual(monthDays(2026, 11).slice(0, 3), [0, 1, 2])
  assert.equal(monthDays(2026, 11).at(-1), 31)
  assert.deepEqual([monthDays(2027, 1)[0], monthDays(2027, 1).length], [1, 28])
})

test('bars rise in a spike around the one pointed at', () => {
  const heights = [0, 1, 2, 3, 4, 5, 6, 7, 8].map(lift)
  assert.equal(heights[0], 1.55)
  const drops = heights.slice(1, 8).map((h, i) => heights[i] - h)
  // Steep at the tip, smoothing out towards the foot.
  assert.ok(drops.every((d, i) => d > 0 && (i === 0 || d < drops[i - 1])))
  assert.deepEqual(heights.slice(7), [1, 1])
  assert.equal(lift(-2), lift(2))
})

test('a duration is told in its two largest parts', () => {
  const units = ['d', 'h', 'm']
  const minute = 60000
  assert.equal(duration(0, units), '1 m')
  assert.equal(duration(59 * minute, units), '59 m')
  assert.equal(duration(125 * minute, units), '2 h 5 m')
  assert.equal(duration(120 * minute, units), '2 h')
  assert.equal(duration((24 * 60 + 3 * 60 + 7) * minute, units), '1 d 3 h')
})

test('the uptime of several days weighs each by what is known of it', () => {
  const day = (up, down, degraded = 0) => ({ date: '2026-12-01', up, degraded, down })
  assert.equal(spanUptime([day(0, 0)]), null)
  assert.equal(spanUptime([day(86400, 0), day(0, 0), day(0, 3600, 3600)]), (100 * 90000) / 93600)
})

test('a day bar takes the worst status of its day', () => {
  // As the server lists them: the order is the order of severity.
  const statuses = [{ id: 1 }, { id: 2 }, { id: 4 }, { id: 5, builtin: 'nodata' }, { id: 6, builtin: 'maintenance' }]
  const day = (...ids) => ids.map((status, i) => ({ from: i, to: i + 1, status }))
  assert.equal(dayWorst(day(4, 1, 2), statuses), 1)
  assert.equal(dayWorst(day(0, 5, 4), statuses), 4)
  assert.equal(dayWorst(day(6, 4), statuses), 4)
  assert.equal(dayWorst(day(0, -1), statuses), -1)
  assert.equal(dayWorst(day(6), statuses), 6)
  assert.equal(dayWorst(day(0, 5), statuses), 0)
  assert.equal(dayWorst(undefined, statuses), 0)
})

test('a caption leaves its grey only where the light of a logo drowns it', () => {
  assert.equal(captionColor([255, 255, 255, 1], false, 0.6), '')
  assert.equal(captionColor([0, 0, 0, 1], false, 0.6), '#ffffff')
  assert.equal(captionColor([255, 255, 255, 1], true, 0.6), '#0f172a')
  assert.equal(captionColor([0, 0, 0, 1], true, 0.6), '')
  // A picture that is mostly empty casts little light.
  assert.equal(captionColor([0, 0, 0, 0.1], false, 0.6), '')
})

test('the block of a new agent reads as lines of .env too', () => {
  assert.equal(envOf('server: viy.example.com:9443\ntoken: viy_a-b_c\nfingerprint: sha256:0f\n'),
    'VIY_SERVER=viy.example.com:9443\nVIY_TOKEN=viy_a-b_c\nVIY_FINGERPRINT=sha256:0f\n')
})

test('a refused value opens the tab it is on', () => {
  assert.equal(tabOf('checks.1.target'), 'checks')
  assert.equal(tabOf('rule'), 'checks')
  for (const field of ['name', 'translations', 'group']) assert.equal(tabOf(field), 'look')
  for (const field of ['view', 'internal']) assert.equal(tabOf(field), 'checks')
})

test('a form that says the same as before has nothing to save', () => {
  const saved = { name: 'a', checks: [{ id: 1, target: 'x', expectCode: 0 }] }
  assert.equal(same(saved, { name: 'a', translations: { en: '' }, checks: [{ id: 1, target: 'x', expectCode: 0, internal: false, overrides: {} }] }), true)
  assert.equal(same(saved, { name: 'b', checks: saved.checks }), false)
  assert.equal(same(saved, { name: 'a', checks: [] }), false)
  assert.equal(same(saved, { name: 'a', checks: [{ id: 1, target: 'x', expectCode: 204 }] }), false)
})

test('each move between pages has its own way of showing', () => {
  const kinds = [['/', '/admin', 'in'], ['/admin/agents', '/', 'out'], ['/admin/agents', '/admin/settings', 'tab'], ['/', '/services/4', 'plate'],
    ['/services/4', '/', 'plate'], ['/', '/events', 'fade'], ['/admin', '/admin/services', ''], ['/', '/', '']]
  for (const [from, to, kind] of kinds) assert.equal(transitionKind(from, to), kind, `${from} ${to}`)
})

test('an issue in words', () => {
  assert.equal(issueText('{a}: the disk is {d} full', { subject: 'ps', detail: '93%' }), 'ps: the disk is 93% full')
  assert.equal(issueText('Mail is not leaving: {d}', { detail: '$& {a}' }), 'Mail is not leaving: $& {a}')
})

test('how serious an issue is, and the worst coming first', () => {
  const kinds = ['memory', 'mail', 'agentOffline'].map((kind) => ({ kind }))
  assert.deepEqual(bySeverity(kinds).map((i) => i.kind), ['agentOffline', 'mail', 'memory'])
  assert.equal(severity({ kind: 'disk', detail: '93%' }), 'warning')
  assert.equal(severity({ kind: 'disk', detail: '95%' }), 'critical')
})

test('a tag picks its services and lets go only of what no other tag holds', () => {
  const tags = [{ id: 1, services: [1, 2] }, { id: 2, services: [2, 3] }]
  const set = (...v) => new Set(v)
  assert.deepEqual(toggleTag(set(9), set(), 1, tags), { services: set(9, 1, 2), pressed: set(1) })
  assert.deepEqual(toggleTag(set(1, 2, 3, 9), set(1, 2), 1, tags), { services: set(2, 3, 9), pressed: set(2) })
})

test('a template is spread over what its tags hold now', () => {
  const tags = [{ id: 1, services: [1, 2] }]
  const template = { tags: [{ id: 1, status: 5 }, { id: 7, status: 9 }], services: [{ id: 3, status: 0 }], overrides: [{ id: 2, status: 6 }, { id: 4, status: 6 }] }
  assert.deepEqual(spread(template, tags), [{ id: 1, status: 5 }, { id: 2, status: 6 }, { id: 3, status: 0 }])
})

test('the locale of times follows the system', () => {
  assert.equal(timeTag('ru', 'h23', false), 'ru-u-hc-h23')
  assert.equal(timeTag('en', 'h12', true), 'en-US-u-hc-h12')
  assert.equal(timeTag('en', 'h23', false), 'en-GB-u-hc-h23')
  assert.equal(timeTag('uk', undefined, true), 'uk')
})

test('checks sorted by service or by type', () => {
  const rows = [{ name: 'b', type: 'http' }, { name: 'a', type: 'tcp' }, { name: 'c', type: 'http' }, { name: 'a', type: 'dns' }]
  assert.deepEqual(sortChecks(rows, 'service').map((r) => r.name + r.type), ['adns', 'atcp', 'bhttp', 'chttp'])
  assert.deepEqual(sortChecks(rows, 'type').map((r) => r.name + r.type), ['adns', 'bhttp', 'chttp', 'atcp'])
  assert.equal(rows[0].name, 'b')
})

test('how many edits wait to be saved on a service page', () => {
  const check = { id: 1, type: 'tcp', target: 'a:1', agent: 'x', interval: 30, timeout: 5, expectCode: 0, skipVerify: false, expect: '', record: 'A', resolver: '' }
  const saved = { id: 7, name: 's', group: 0, rule: 'all', view: 'history', checks: [check, { ...check, id: 2 }] }
  assert.equal(countChanges(saved, saved), 0)
  assert.equal(countChanges(saved, { ...saved, checks: [{ ...check, target: 'b:2' }, saved.checks[1]] }), 1)
  assert.equal(countChanges(saved, { ...saved, checks: [saved.checks[0]] }), 1)
  assert.equal(countChanges(saved, { ...saved, checks: [...saved.checks, { ...check, id: undefined }] }), 1)
  assert.equal(countChanges(saved, { ...saved, view: 'status', group: 3, tags: [1] }), 3)
})

test('what each level of view gives visitors', () => {
  assert.deepEqual(['status', 'days', 'history'].map((v) => shows(v, 'days')), [false, true, true])
  assert.deepEqual(['status', 'days', 'history'].map((v) => shows(v, 'page')), [false, true, true])
  assert.deepEqual(['status', 'days', 'history'].map((v) => shows(v, 'graph')), [false, false, true])
})

test('runs of a check that came out alike fold into one line', () => {
  const e = (at, level, reason = '', ms = 1) => ({ at, level, reason, ms })
  assert.deepEqual(foldRepeats([]), [])
  const rows = foldRepeats([e(1, 'ok'), e(2, 'ok'), e(3, 'error', 'refused'), e(4, 'error', 'refused', 9), e(5, 'error', 'timeout'), e(6, 'ok')])
  assert.deepEqual(rows.map((r) => [r.level, r.reason, r.count, r.from, r.to]), [['ok', '', 2, 1, 2], ['error', 'refused', 2, 3, 4], ['error', 'timeout', 1, 5, 5], ['ok', '', 1, 6, 6]])
  // The line says what the latest of the alike said.
  assert.equal(rows[1].ms, 9)
  // Alike only in a row: the same come back after others as a line of their own.
  assert.equal(foldRepeats([e(1, 'ok'), e(2, 'error', 'dns'), e(3, 'ok')]).length, 3)
})
