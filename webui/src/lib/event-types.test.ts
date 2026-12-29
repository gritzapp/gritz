import { describe, it, expect } from 'vitest'
import { attrName } from './event-types'

describe('attrName', () => {
  it('names an attr by its label', () => {
    expect(attrName({ key: 'severity', label: 'Severity' })).toBe('Severity')
  })

  it('names an attr by its key when it has no label', () => {
    expect(attrName({ key: 'severity', label: '' })).toBe('severity')
    expect(attrName({ key: 'severity', label: '  ' })).toBe('severity')
  })
})
