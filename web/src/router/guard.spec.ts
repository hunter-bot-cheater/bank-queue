import { describe, expect, it } from 'vitest'
import { guardTarget } from '@/router/guard'

describe('guardTarget', () => {
  const hall = { name: 'Hall', meta: { public: true }, fullPath: '/' }
  const teller = { name: 'Teller', meta: {}, fullPath: '/teller' }

  it('lets guests open public pages', () => {
    expect(guardTarget(hall, '')).toBe(true)
  })

  it('sends guests to login with a redirect', () => {
    expect(guardTarget(teller, '')).toEqual({
      path: '/login',
      query: { redirect: '/teller' },
    })
  })

  it('sends logged-in users away from auth pages', () => {
    const login = { name: 'Login', meta: { public: true }, fullPath: '/login' }
    expect(guardTarget(login, 'token')).toBe('/')
  })

  it('lets logged-in users through', () => {
    expect(guardTarget(teller, 'token')).toBe(true)
  })
})
