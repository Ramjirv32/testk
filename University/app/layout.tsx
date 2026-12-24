import type { Metadata } from "next";
import "./globals.css";
import Script from "next/script";
import LayoutWrapper from "@/components/layout/LayoutWrapper";
import NavigationReloader from "@/components/layout/NavigationReloader";
import { AuthProvider } from "@/contexts/AuthContext";
import { CurrencyProvider } from "@/contexts/CurrencyContext";
import CookieConsent from "@/components/CookieConsent";

const SITE_URL = process.env.NEXT_PUBLIC_SITE_URL || "https://toprankinguniversity.com";

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: {
    default: "Top Ranking University — Compare Universities, Rankings & Courses",
    template: "%s | Top Ranking University",
  },
  description:
    "Explore QS/THE/NIRF rankings, courses, fees, scholarships and admissions for universities worldwide, with psychometric guidance and expert counselling.",
  keywords: ["university rankings", "study abroad", "QS rankings", "college admissions", "scholarships", "TRU"],
  alternates: { canonical: "/" },
  openGraph: {
    type: "website",
    siteName: "Top Ranking University",
    url: SITE_URL,
    title: "Top Ranking University — Compare Universities, Rankings & Courses",
    description:
      "Explore QS/THE/NIRF rankings, courses, fees, scholarships and admissions for universities worldwide.",
    images: [{ url: "/images/tru-icon.png", width: 512, height: 512, alt: "Top Ranking University" }],
  },
  twitter: {
    card: "summary_large_image",
    title: "Top Ranking University",
    description: "Compare universities, rankings, courses and scholarships in one place.",
    images: ["/images/tru-icon.png"],
  },
  robots: { index: true, follow: true },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" suppressHydrationWarning data-scroll-behavior="smooth">
      <head>
        {}
        <link rel="shortcut icon" type="image/x-icon" href="/images/tru-icon.png" />

        {}
        <link href="/vendor/fontawesome/css/all.min.css" rel="stylesheet" />

        {}
        {/* Self-hosted fonts: no third-party CSS, no render-blocking CDN and the
            window "load" event no longer waits on fonts.googleapis.com. */}
        <link rel="stylesheet" href="/css/fonts.css?v=2" />

        {}
        

        {}
        

        {}
        <link href="/vendor/bootstrap.min.css" rel="stylesheet" />

        <link rel="stylesheet" href="/css/includes/all.min.css" />
        <link rel="stylesheet" href="/css/includes/bootstrap.min.css" />
        <link rel="stylesheet" href="/css/includes/owl.carousel.min.css" />
        <link rel="stylesheet" href="/css/includes/style.css" />
        <link rel="stylesheet" href="/css/includes/aos.css" />
        <link rel="stylesheet" href="/css/includes/toastr.min.css" />
        <link rel="stylesheet" href="/css/includes/animate.css" />
        <link rel="stylesheet" href="/css/auth/login.css" />
        <link rel="stylesheet" href="/css/includes/blue-theme.css" />
        <link rel="stylesheet" href="/css/includes/bordered-theme.css" />
        <link rel="stylesheet" href="/css/includes/main.css" />
        <link rel="stylesheet" href="/css/includes/responsive.css" />
        <link rel="stylesheet" href="/css/includes/semi-dark.css" />
        <link rel="stylesheet" href="/css/includes/pace.min.css" />
        <link rel="stylesheet" href="/css/includes/font-awesome.css" />
        <link rel="stylesheet" href="/css/includes/bootstrap-extended.css" />

        {}
        <link rel="stylesheet" href="/css/blog/blog-page.css" />
        <link rel="stylesheet" href="/css/blog/blog-list.css" />
        <link rel="stylesheet" href="/css/blog/blog-category.css" />
        <link rel="stylesheet" href="/css/blog/blog-detail.css" />

        {}
        <link rel="stylesheet" href="/css/includes/institute.css" />
        <link rel="stylesheet" href="/css/includes/all-university.css" />
      </head>
      <body className="custom-cursor">
        <div className="custom-cursor__cursor"></div>
        <div className="custom-cursor__cursor-two"></div>

        <AuthProvider>
          <CurrencyProvider>
            <NavigationReloader />
            <LayoutWrapper>{children}</LayoutWrapper>
            <CookieConsent />
          </CurrencyProvider>
        </AuthProvider>

        {}
        <Script src="/vendor/jquery-3.7.1.min.js" strategy="afterInteractive" />

        {}
        <Script src="/vendor/bootstrap.bundle.min.js" strategy="afterInteractive" />

        {}
        

        {}
        <Script src="/vendor/toastr.min.js" strategy="afterInteractive" />

        {}
        

        {}
        

        {}
        

        {}
        <Script src="/vendor/sweetalert2.min.js" strategy="afterInteractive" />

        {/* FontAwesome CSS is loaded in head; JS script removed to prevent DOM mutation removeChild errors */}


        {}
        <Script src="/js/plugins/owl.carousel.min.js" strategy="afterInteractive" />
        <Script src="/js/plugins/aos.js" strategy="afterInteractive" />
        <Script src="/js/custom.js" strategy="afterInteractive" />
      </body>
    </html>
  );
}
