'use client';

import React, { useEffect, useRef, useState } from 'react';
import { ExternalLink } from "lucide-react";
import { getCurrencySymbol, convertToINR } from '../types';
import {
    Chart,
    BarController,
    BarElement,
    CategoryScale,
    LinearScale,
    Tooltip,
    Legend,
} from 'chart.js';

Chart.register(
    BarController,
    BarElement,
    CategoryScale,
    LinearScale,
    Tooltip,
    Legend
);

interface PlacementYearSummary {
    year: string;
    placed_students?: number;
    companies_count?: number;
    average_package?: string;
    mode?: string;
}

interface SectorWisePlacement {
    year?: string | number;
    sector: string;
    key_companies?: string;
    companies?: string;
    students_count?: number;
    percentage?: number;
    percent?: number;
}

interface GenderBasedPlacement {
    year: string | number;
    male_placed: number;
    female_placed: number;
    male_percent: number;
    female_percent: number;
    total_placed?: number;
}

interface PlacementData {
    year?: number | string;
    highest_package: number;
    average_package: number;
    median_package: number;
    placement_rate_percent: number;
    total_students_placed: number;
    total_companies_visited: number;
    total_offers?: number;
    total_registered_students?: number;
    package_currency: string;
    placement_highlights?: string;
    notable_achievements_callout?: string;
    graduate_outcomes_note?: string;
    placement_statistics_3year?: PlacementYearSummary[];
    placement_comparison_last_3_years?: any[];
    top_recruiters?: string[];
    sector_wise_placement_last_3_years?: SectorWisePlacement[];
    gender_based_placement_last_3_years?: GenderBasedPlacement[];
    data_sources?: { title: string; url?: string; type?: string }[];
}

interface PlacementStatisticsProps {
    placements: PlacementData;
    country?: string;
}

export default function PlacementStatistics({ placements, country }: PlacementStatisticsProps) {
    const placementChartRef = useRef<Chart | null>(null);
    const [placementChartAnimated, setPlacementChartAnimated] = useState(false);

    // Scroll observer
    useEffect(() => {
        const observerOptions = {
            threshold: 0.05,
            rootMargin: '0px'
        };

        const placementObserver = new IntersectionObserver((entries) => {
            entries.forEach(entry => {
                if (entry.isIntersecting && !placementChartAnimated) {
                    setPlacementChartAnimated(true);
                }
            });
        }, observerOptions);

        const placementCanvas = document.getElementById('placementChart');
        if (placementCanvas) placementObserver.observe(placementCanvas);

        const timer = setTimeout(() => {
            setPlacementChartAnimated(true);
        }, 1200);

        return () => {
            if (placementCanvas) placementObserver.unobserve(placementCanvas);
            clearTimeout(timer);
        };
    }, []);

    // Create Grouped Bar Chart matching the design (Placed Students & Average LPA)
    useEffect(() => {
        if (!placementChartAnimated) return;

        const canvas = document.getElementById('placementChart') as HTMLCanvasElement;
        if (!canvas) return;
        if (placementChartRef.current) placementChartRef.current.destroy();

        const ctx = canvas.getContext('2d');
        if (!ctx) return;

        const comparisonData = placements.placement_comparison_last_3_years || [];
        if (comparisonData.length === 0) return;

        const years = comparisonData.map(c => c.year ? c.year.toString() : '');
        const placedStudents = comparisonData.map(c => {
            if (c.placed_students) return Number(c.placed_students);
            return 0;
        });
        const avgPackages = comparisonData.map(c => {
            if (c.average_package) {
                const cur = c.package_currency || placements.package_currency || 'INR';
                const inrVal = convertToINR(c.average_package, cur, country || '');
                return +(inrVal / 100000).toFixed(2) || Number(c.average_package) || 0;
            }
            return 0;
        });

        placementChartRef.current = new Chart(ctx, {
            type: 'bar',
            data: {
                labels: years,
                datasets: [
                    {
                        label: 'Placed Students',
                        data: placedStudents.map(() => 0),
                        backgroundColor: '#070642', // Theme navy (same as fee structure)
                        borderRadius: 6,
                        yAxisID: 'y',
                        barPercentage: 0.5,
                        categoryPercentage: 0.7,
                    },
                    {
                        label: 'Average Package (LPA)',
                        data: avgPackages.map(() => 0),
                        backgroundColor: '#9a3197', // Theme primary (same as fee structure)
                        borderRadius: 6,
                        yAxisID: 'y1',
                        barPercentage: 0.5,
                        categoryPercentage: 0.7,
                    },
                ],
            },
            options: {
                responsive: true,
                maintainAspectRatio: false,
                plugins: {
                    legend: {
                        display: true,
                        position: 'top',
                        labels: {
                            usePointStyle: true,
                            boxWidth: 10,
                            font: { size: 12, weight: 'bold' }
                        }
                    },
                    tooltip: {
                        backgroundColor: 'rgba(15, 23, 42, 0.95)',
                        titleColor: '#fff',
                        bodyColor: '#fff',
                        padding: 12,
                        callbacks: {
                            label: function (context) {
                                const label = context.dataset.label || '';
                                const value = context.raw as number;
                                if (label.includes('LPA')) {
                                    return `${label}: ₹${value.toFixed(2)} LPA`;
                                }
                                return `${label}: ${value.toLocaleString()}`;
                            }
                        }
                    }
                },
                scales: {
                    y: {
                        type: 'linear',
                        display: true,
                        position: 'left',
                        beginAtZero: true,
                        grid: { color: 'rgba(0,0,0,0.06)' },
                        title: {
                            display: true,
                            text: 'Placed Students',
                            font: { weight: 'bold' }
                        }
                    },
                    y1: {
                        type: 'linear',
                        display: true,
                        position: 'right',
                        beginAtZero: true,
                        grid: { drawOnChartArea: false },
                        title: {
                            display: true,
                            text: 'Average Package (LPA)',
                            font: { weight: 'bold' }
                        }
                    },
                    x: {
                        grid: { display: false }
                    },
                },
                animation: {
                    duration: 1800,
                    easing: 'easeOutQuart',
                },
            },
        });

        // Trigger animation
        setTimeout(() => {
            if (placementChartRef.current) {
                placementChartRef.current.data.datasets[0].data = placedStudents;
                placementChartRef.current.data.datasets[1].data = avgPackages;
                placementChartRef.current.update();
            }
        }, 100);

        return () => {
            if (placementChartRef.current) placementChartRef.current.destroy();
        };
    }, [placements, placementChartAnimated]);

    const formatPackage = (pkg: number, currency: string = 'INR'): string => {
        if (pkg === undefined || pkg === null || pkg <= 0 || pkg === -1) return '-';
        const upper = currency ? currency.toUpperCase().trim() : 'INR';
        const sym = getCurrencySymbol(upper);
        
        if (upper === 'INR' || upper === 'LPA') {
            if (pkg >= 100000) {
                const lakhs = (pkg / 100000).toFixed(2);
                return `${sym}${lakhs} LPA`;
            }
            if (pkg > 0 && pkg < 200) {
                return `${sym}${pkg.toFixed(2)} LPA`;
            }
            return `${sym}${pkg.toLocaleString()}`;
        }
        
        let localStr = '';
        if (pkg >= 1000000) {
            localStr = `${sym}${(pkg / 1000000).toFixed(2)}M`;
        } else if (pkg >= 1000) {
            localStr = `${sym}${(pkg / 1000).toFixed(0)}K`;
        } else if (pkg > 0 && pkg < 200) {
            localStr = `${sym}${pkg.toFixed(2)} Lakhs`;
        } else {
            localStr = `${sym}${pkg.toLocaleString()}`;
        }

        const inrVal = convertToINR(pkg, upper, country || '');
        if (inrVal > 0) {
            const lpaVal = (inrVal / 100000).toFixed(2);
            if (upper !== 'INR' && upper !== 'LPA') {
                return `${localStr} (₹${lpaVal} LPA)`;
            }
        }
        return localStr;
    };

    const formatValue = (val: any): string => {
        if (val === null || val === undefined || val === '' || val === 0 || val === -1 || val === '-1') return '-';
        if (typeof val === 'number') {
            if (val <= 0) return '-';
            return val.toLocaleString();
        }
        return String(val);
    };

    return (
        <div className="flex flex-col gap-8 w-full max-w-7xl mx-auto">
            {/* 1. Placement Statistics (3-Year) Summary Table */}
            {placements.placement_statistics_3year && placements.placement_statistics_3year.length > 0 && (
                <section className="bg-white rounded-2xl p-6 shadow-sm border border-slate-100">
                    <h2 className="text-xl font-bold text-slate-800 mb-4 flex items-center gap-2">
                        <span className="w-1.5 h-6 bg-purple-600 rounded-full inline-block"></span>
                        Placement Statistics (3-Year)
                    </h2>
                    <div className="overflow-x-auto">
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th className="py-3.5 px-4 font-semibold rounded-l-lg">Year</th>
                                    <th className="py-3.5 px-4 font-semibold">Placed</th>
                                    <th className="py-3.5 px-4 font-semibold">Companies</th>
                                    <th className="py-3.5 px-4 font-semibold">Average Package</th>
                                    <th className="py-3.5 px-4 font-semibold rounded-r-lg">Mode</th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-slate-100 text-slate-700 text-sm">
                                {placements.placement_statistics_3year.map((row, idx) => (
                                    <tr key={idx} className="hover:bg-slate-50 transition-colors">
                                        <td className="py-3.5 px-4 font-bold text-slate-800">{row.year}</td>
                                        <td className="py-3.5 px-4 font-medium">{formatValue(row.placed_students)}</td>
                                        <td className="py-3.5 px-4 font-medium">{formatValue(row.companies_count)}</td>
                                        <td className="py-3.5 px-4 font-semibold text-purple-700">
                                            {row.average_package ? (row.average_package.startsWith('₹') ? row.average_package : `Avg ${row.average_package}`) : '-'}
                                        </td>
                                        <td className="py-3.5 px-4">
                                            <span className="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-emerald-50 text-emerald-700 border border-emerald-200">
                                                {row.mode || 'On-Campus'}
                                            </span>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </section>
            )}

            {/* 2. Headline Placement Statistics & KPI Grid */}
            <section className="bg-white rounded-2xl p-6 shadow-sm border border-slate-100">
                <div className="flex flex-wrap items-center justify-between gap-4 mb-6">
                    <h2 className="text-xl font-bold text-slate-800 flex items-center gap-2">
                        <span className="w-1.5 h-6 bg-purple-600 rounded-full inline-block"></span>
                        Placement Statistics {placements?.year ? `(${placements.year})` : ''}
                    </h2>
                </div>

                {/* 6 KPI Cards matching reference design */}
                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
                    {/* Card 1: Green Accent - Average Package */}
                    <div className="bg-emerald-500 text-white rounded-2xl p-5 flex flex-col justify-between shadow-md relative overflow-hidden">
                        <div className="flex items-center justify-between">
                            <span className="text-3xl font-extrabold tracking-tight">
                                {formatPackage(placements.average_package, placements.package_currency)}
                            </span>
                        </div>
                        <span className="text-emerald-100 text-sm font-medium mt-3">
                            {placements.package_currency === 'INR' || !placements.package_currency ? 'Average Package' : 'Median / Average Salary'}
                        </span>
                    </div>

                    {/* Card 2: Placement Percentage */}
                    <div className="bg-slate-50 border border-slate-200 rounded-2xl p-5 flex flex-col justify-between">
                        <div className="flex items-center justify-between">
                            <span className="text-3xl font-extrabold text-slate-800">
                                {placements.placement_rate_percent && placements.placement_rate_percent > 0 ? `${placements.placement_rate_percent}%` : '-'}
                            </span>
                        </div>
                        <span className="text-slate-500 text-sm font-medium mt-3">
                            {placements.package_currency === 'INR' || !placements.package_currency ? 'Placement Percentage' : 'Employment / Placement Rate'}
                        </span>
                    </div>

                    {/* Card 3: Total Registrations / Offers */}
                    <div className="bg-slate-50 border border-slate-200 rounded-2xl p-5 flex flex-col justify-between">
                        <div className="flex items-center justify-between">
                            <span className="text-3xl font-extrabold text-slate-800">
                                {placements.total_offers ? placements.total_offers.toLocaleString() : (placements.total_registered_students ? placements.total_registered_students.toLocaleString() : '-')}
                            </span>
                        </div>
                        <span className="text-slate-500 text-sm font-medium mt-3">Total Offers / Registrations</span>
                    </div>

                    {/* Card 4: Highest Package */}
                    <div className="bg-slate-50 border border-slate-200 rounded-2xl p-5 flex flex-col justify-between">
                        <div className="flex items-center justify-between">
                            <span className="text-3xl font-extrabold text-purple-700">
                                {formatPackage(placements.highest_package, placements.package_currency)}
                            </span>
                        </div>
                        <span className="text-slate-500 text-sm font-medium mt-3">Highest Package</span>
                    </div>

                    {/* Card 5: Total Students Placed */}
                    <div className="bg-slate-50 border border-slate-200 rounded-2xl p-5 flex flex-col justify-between">
                        <div className="flex items-center justify-between">
                            <span className="text-3xl font-extrabold text-slate-800">
                                {placements.total_students_placed ? placements.total_students_placed.toLocaleString() : '-'}
                            </span>
                        </div>
                        <span className="text-slate-500 text-sm font-medium mt-3">Total Students Placed</span>
                    </div>

                    {/* Card 6: Recruiter Count */}
                    <div className="bg-slate-50 border border-slate-200 rounded-2xl p-5 flex flex-col justify-between">
                        <div className="flex items-center justify-between">
                            <span className="text-3xl font-extrabold text-slate-800">
                                {placements.total_companies_visited ? `${placements.total_companies_visited}+` : '-'}
                            </span>
                        </div>
                        <span className="text-slate-500 text-sm font-medium mt-3">Recruiter Count</span>
                    </div>
                </div>

                {/* Highlights Text Box */}
                {placements.placement_highlights && (
                    <div className="mt-6 bg-slate-50 border border-slate-200 rounded-xl p-5 text-slate-700 text-sm leading-relaxed">
                        {placements.placement_highlights}
                    </div>
                )}

                {/* Purple Callout Strip */}
                {placements.notable_achievements_callout && (
                    <div className="mt-4 bg-purple-50 border border-purple-200 text-purple-900 rounded-xl p-4 text-sm font-medium flex items-center gap-3">
                        <span className="text-purple-600 font-bold">★ Notable Milestone:</span>
                        <span>{placements.notable_achievements_callout}</span>
                    </div>
                )}
            </section>

            {/* 3. Placement Comparison (Dual Grouped Bar Chart + Table) */}
            {placements.placement_comparison_last_3_years && placements.placement_comparison_last_3_years.length > 0 && (
                <section className="bg-white rounded-2xl p-6 shadow-sm border border-slate-100">
                    <h2 className="section-title">Placement Comparison (Multi-Year)</h2>
                    <div className="w-full h-80 relative">
                        <canvas id="placementChart"></canvas>
                    </div>

                    {/* Accompanying Salary Comparison Table */}
                    <div className="mt-6 overflow-x-auto">
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Year</th>
                                    <th>Placed Students</th>
                                    <th>Average Package</th>
                                    <th>Placement Rate</th>
                                </tr>
                            </thead>
                            <tbody>
                                {placements.placement_comparison_last_3_years.map((comp, idx) => (
                                    <tr key={idx}>
                                        <td>{comp.year}</td>
                                        <td>{formatValue(comp.placed_students)}</td>
                                        <td style={{ color: "var(--primary, #9a3197)", fontWeight: 700 }}>
                                            {comp.average_package ? (typeof comp.average_package === 'number' && comp.average_package < 200 ? `₹${comp.average_package} LPA` : formatPackage(comp.average_package, comp.package_currency)) : '-'}
                                        </td>
                                        <td>
                                            {comp.placement_percentage || comp.employment_rate_percent ? `${comp.placement_percentage || comp.employment_rate_percent}%` : '-'}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </section>
            )}

            {/* 4. Top Recruiters Grid */}
            {placements.top_recruiters && placements.top_recruiters.length > 0 && (
                <section className="bg-white rounded-2xl p-6 shadow-sm border border-slate-100">
                    <h2 className="section-title">Top Recruiters</h2>
                    <div className="flex flex-wrap gap-2.5">
                        {placements.top_recruiters.map((recruiter, idx) => (
                            <span 
                                key={idx}
                                className="px-4 py-2 bg-slate-50 border border-slate-200 rounded-xl text-sm font-semibold text-slate-700 hover:border-purple-300 hover:bg-purple-50 transition-all shadow-2xs"
                            >
                                {recruiter}
                            </span>
                        ))}
                    </div>
                </section>
            )}

            {/* 5. Sector-wise Placements Table */}
            {placements.sector_wise_placement_last_3_years && placements.sector_wise_placement_last_3_years.length > 0 && (
                <section className="bg-white rounded-2xl p-6 shadow-sm border border-slate-100">
                    <h2 className="section-title">Sector-wise Placements</h2>
                    <div className="overflow-x-auto">
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Sector</th>
                                    <th>Key Companies</th>
                                    <th style={{ textAlign: "right" }}>Placed Count / Share</th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-slate-100 text-slate-700 text-sm">
                                {placements.sector_wise_placement_last_3_years.map((s, idx) => (
                                    <tr key={idx} className="hover:bg-slate-50 transition-colors">
                                        <td className="py-3.5 px-4 font-bold text-slate-800">{s.sector}</td>
                                        <td className="py-3.5 px-4 text-slate-600">{s.key_companies || s.companies || '-'}</td>
                                        <td className="py-3.5 px-4 text-right font-semibold text-slate-800">
                                            {s.students_count ? `${s.students_count} students` : ''} 
                                            {s.percentage || s.percent ? ` (${s.percentage || s.percent}%)` : ''}
                                            {!s.students_count && !s.percentage && !s.percent ? '-' : ''}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </section>
            )}

            {/* 6. Gender-based Placements Table */}
            {placements.gender_based_placement_last_3_years && placements.gender_based_placement_last_3_years.length > 0 && (
                <section className="bg-white rounded-2xl p-6 shadow-sm border border-slate-100">
                    <h2 className="section-title">Gender-based Placements</h2>
                    <div className="overflow-x-auto">
                        <table className="data-table">
                            <thead>
                                <tr>
                                    <th>Year</th>
                                    <th>Male Placed</th>
                                    <th>Female Placed</th>
                                    <th style={{ textAlign: "right" }}>Total Placed</th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-slate-100 text-slate-700 text-sm">
                                {placements.gender_based_placement_last_3_years.map((g, idx) => (
                                    <tr key={idx} className="hover:bg-slate-50 transition-colors">
                                        <td className="py-3.5 px-4 font-bold text-slate-800">{g.year}</td>
                                        <td className="py-3.5 px-4">
                                            <span className="font-semibold text-slate-800">{formatValue(g.male_placed)}</span>
                                            {g.male_percent ? <span className="text-xs text-slate-500 ml-1.5 font-normal">({g.male_percent}%)</span> : null}
                                        </td>
                                        <td className="py-3.5 px-4">
                                            <span className="font-semibold text-slate-800">{formatValue(g.female_placed)}</span>
                                            {g.female_percent ? <span className="text-xs text-slate-500 ml-1.5 font-normal">({g.female_percent}%)</span> : null}
                                        </td>
                                        <td className="py-3.5 px-4 text-right font-bold text-slate-900">
                                            {formatValue(g.total_placed || (Number(g.male_placed || 0) + Number(g.female_placed || 0)))}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </section>
            )}

            {/* 7. Data Sources Citation Box — Styled with data-table */}
            {placements.data_sources && placements.data_sources.length > 0 && (
                <section className="content-section">
                    <h2 className="section-title">Data Sources & Official Filings</h2>
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th style={{ width: "45%" }}>Source Document / Organization</th>
                                <th style={{ width: "20%" }}>Category / Type</th>
                                <th>Official Link</th>
                            </tr>
                        </thead>
                        <tbody>
                            {placements.data_sources.map((src, idx) => (
                                <tr key={idx}>
                                    <td>{src.title}</td>
                                    <td>
                                        <span style={{
                                            display: "inline-block",
                                            padding: "3px 10px",
                                            borderRadius: "12px",
                                            fontSize: "12px",
                                            fontWeight: 700,
                                            background: "var(--primary-light, #fef1fb)",
                                            color: "var(--primary, #9a3197)",
                                        }}>
                                            {src.type || "Placement Report"}
                                        </span>
                                    </td>
                                    <td>
                                        {src.url ? (() => {
                                            const cleanUrl = src.url.startsWith("http") ? src.url : `https://${src.url}`;
                                            const isLong = cleanUrl.length >= 40;
                                            return (
                                                <a
                                                    href={cleanUrl}
                                                    target="_blank"
                                                    rel="noopener noreferrer"
                                                    title={cleanUrl}
                                                    style={{
                                                        display: "inline-flex",
                                                        alignItems: "center",
                                                        gap: "6px",
                                                        padding: isLong ? "6px 14px" : "0",
                                                        borderRadius: isLong ? "8px" : "0",
                                                        background: isLong ? "var(--primary-light, #fef1fb)" : "transparent",
                                                        border: isLong ? "1px solid rgba(154, 49, 151, 0.25)" : "none",
                                                        color: "var(--primary, #9a3197)",
                                                        fontWeight: 600,
                                                        fontSize: "13px",
                                                        textDecoration: "none",
                                                        transition: "all 0.2s ease",
                                                    }}
                                                >
                                                    <span>{isLong ? "Go to link" : cleanUrl}</span>
                                                    <ExternalLink style={{ width: 13, height: 13, flexShrink: 0 }} />
                                                </a>
                                            );
                                        })() : (
                                            "-"
                                        )}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </section>
            )}
        </div>
    );
}
