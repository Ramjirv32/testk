'use client'

import { usePathname } from 'next/navigation'
import Header from '@/components/Header'
import Footer from '@/components/Footer'

export default function LayoutWrapper({ children }: { children: React.ReactNode }) {
  const pathname = usePathname()
  const isAuthPage = pathname === '/login' || pathname === '/signup' || pathname === '/forgot-password' || pathname === '/reset-password'
  const isDashboardPage = pathname?.startsWith('/user-dashboard')
  const isAdminPage = pathname?.startsWith('/admin')
  // The student area renders its own fixed sidebar (Laravel layouts/app2),
  // so the public Header/Footer must not wrap it.
  const isStudentArea = pathname?.startsWith('/student')
  // TRU AI is a full-height chat app — no footer on that page alone.
  const isTruAiPage = pathname === '/tru-ai'

  if (isAuthPage || isDashboardPage || isAdminPage || isStudentArea) {
    return <>{children}</>
  }

  if (isTruAiPage) {
    return (
      <div style={{ height: '100dvh', display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        {/* Own stacking context above page sections (many pages use .section1
            with z-index: 1100), otherwise navbar dropdowns open behind page
            content on pages like /filter_university and /all-blogs. */}
        <div style={{ flexShrink: 0, position: 'relative', zIndex: 2000 }}>
          <Header />
        </div>
        <div id="app" style={{ flex: 1, minHeight: 0, overflow: 'hidden' }}>
          <main style={{ height: '100%', minHeight: 0, overflow: 'hidden' }}>{children}</main>
        </div>
      </div>
    )
  }

  return (
    <>
      <div style={{ position: 'relative', zIndex: 2000 }}>
        <Header />
      </div>
      <div id="app">
        <main>{children}</main>
      </div>
      {!isTruAiPage && <Footer />}
    </>
  )
}
