import type { CSSProperties } from 'react'
import { Toaster as Sonner, type ToasterProps } from 'sonner'
import { useTernaryDarkMode } from 'usehooks-ts'
import { THEME_OPTIONS } from '@/components/theme-toggle'

function Toaster(props: ToasterProps) {
  const { isDarkMode } = useTernaryDarkMode(THEME_OPTIONS)
  return (
    <Sonner
      theme={isDarkMode ? 'dark' : 'light'}
      className="toaster group"
      style={
        {
          '--normal-bg': 'var(--popover)',
          '--normal-text': 'var(--popover-foreground)',
          '--normal-border': 'var(--border)',
        } as CSSProperties
      }
      {...props}
    />
  )
}

export { Toaster }
