const { Given, Then } = require('@cucumber/cucumber')
const fs = require('node:fs')
const assert = require('node:assert/strict')

Given('simplify-kogen-executor: the Antigravity package sources', function () {
  const dir = 'executor/antigravity/'
  this.sources = Object.fromEntries(fs.readdirSync(dir).filter(n => n.endsWith('.go')).map(n => [n, fs.readFileSync(dir + n, 'utf8')]))
})

Then('simplify-kogen-executor: only the role selects the mode and instructions', function (table) {
  const [removed, shape, other] = table.raw()
  const all = Object.values(this.sources).join('\n')
  const issues = removed.slice(1).filter(token => all.includes(token))
  if (!/type adapter struct\s*\{\s*\}/.test(all)) issues.push('adapter not empty')
  for (const [name, index] of [['antigravity.go', 1], ['stream.go', 2]]) {
    const branch = this.sources[name].match(/if\s+(?:s\.task\.Role|role)\s*==\s*executor\.(\w+)\s*\{([^{}]*)\}\s*else\s*\{([^{}]*)\}/)
    if (!branch || branch[1] !== shape[0] || !branch[2].includes('"' + shape[index]) || !branch[3].includes('"' + other[index])) issues.push(name + ': wrong role selection')
  }
  assert.deepEqual(issues, [])
})

Then('simplify-kogen-executor: checkpoint checks retain presence without repeating submission validation', function (table) {
  const [[, id, totals], [, dash, chars, usage]] = table.raw()
  const q = this.sources['question.go']
  const submission = this.sources['submission.go']
  const issues = []
  if (!q.includes(`q.${id} == ""`) && !q.includes(`q.${id} != ""`)) issues.push(id)
  if (!q.includes(`q.${totals} == nil`) && !q.includes(`q.${totals} != nil`)) issues.push(totals)
  if (q.includes('"-"') || !submission.includes('strings.HasPrefix(env.ID, "-")')) issues.push(dash)
  for (const token of ['unicode.IsSpace', 'unicode.IsControl']) {
    if (q.includes(token) || !submission.includes(token)) issues.push(chars + ': ' + token)
  }
  if (/<\s*0|q\.Totals\./.test(q) || !submission.includes('*n < 0')) issues.push(usage)
  assert.deepEqual(issues, [])
})
