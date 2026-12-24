

export const API_URL = (process.env.NEXT_PUBLIC_GO_API_URL || 'http://localhost:7500').replace(/\/$/, '');
export const GRE_API_URL = (process.env.NEXT_PUBLIC_GRE_API_URL || 'http://localhost:11000').replace(/\/$/, '');
export const WS_URL = API_URL.replace(/^http/, 'ws');

// Python Serper API URL for college search and statistics (AI Server)
export const SERPER_API_URL = process.env.NEXT_PUBLIC_SERPER_API_URL || 'http://localhost:7500';
export const SERPER_WS_URL = SERPER_API_URL.replace(/^http/, 'ws');

// Scraper pipeline API. Per-section college files are now served natively
// by the Go engine (/api/find-college, /api/file) from college_details, the
// same origin as API_URL. (The old same-origin /api/scraper proxy pointed at
// a prefix the engine never served, so every section fetch 404'd.)
export const SCRAPER_API_URL = API_URL;
export const SCRAPER_WS_URL = SCRAPER_API_URL.replace(/^http/, 'ws');

export const NEXT_API_URL = (process.env.NEXT_PUBLIC_API_URL || 'http://localhost:7500').replace(/\/$/, '');

export const config = {
    apiUrl: API_URL,
    serperApiUrl: SERPER_API_URL,
    scraperApiUrl: SCRAPER_API_URL,
    nextApiUrl: NEXT_API_URL,

    features: {
        enableTests: true,
        enableCollegeSubmission: true,
        enableAdminPanel: true,
    },

    app: {
        name: 'University Portal',
        version: '1.0.0',
    },
};

export function buildUrl(baseUrl: string, params?: Record<string, string | number | boolean>): string {
    if (!params) return baseUrl;

    const queryString = Object.entries(params)
        .filter(([_, value]) => value !== undefined && value !== null)
        .map(([key, value]) => `${encodeURIComponent(key)}=${encodeURIComponent(String(value))}`)
        .join('&');

    return queryString ? `${baseUrl}?${queryString}` : baseUrl;
}

export default config;
