import assert from 'node:assert/strict'
import test from 'node:test'
import { suggestTaskDescriptions } from '../src/utils/taskDescriptions.ts'

test('suggests common tasks from a typed prefix', () => {
  assert.equal(suggestTaskDescriptions('inv')[0], 'Investigating the bug')
  assert.equal(suggestTaskDescriptions('inf')[0], 'Information gathering')
  assert.equal(suggestTaskDescriptions('test')[0], 'Testing')
  assert.equal(suggestTaskDescriptions('high')[0], 'High Level Design')
  assert.equal(suggestTaskDescriptions('low')[0], 'Low Level Design')
  assert.equal(suggestTaskDescriptions('feature p')[0], 'Feature Planning')
})

test('matches case-insensitively and normalizes whitespace', () => {
  assert.equal(suggestTaskDescriptions('  CODE   REV  ')[0], 'Code review')
})

test('prioritizes phrase prefixes but also matches later words', () => {
  const suggestions = suggestTaskDescriptions('bug')
  assert.equal(suggestions[0], 'Bug fixing')
  assert.ok(suggestions.includes('Investigating the bug'))
})

test('does not suggest empty, unknown or already completed descriptions', () => {
  assert.deepEqual(suggestTaskDescriptions('   '), [])
  assert.deepEqual(suggestTaskDescriptions('Custom ticket XYZ-123'), [])
  assert.deepEqual(suggestTaskDescriptions('Investigating the bug'), [])
})

test('limits suggestions to five unique results', () => {
  const suggestions = suggestTaskDescriptions('t')
  assert.equal(suggestions.length, 5)
  assert.equal(new Set(suggestions).size, suggestions.length)
})
