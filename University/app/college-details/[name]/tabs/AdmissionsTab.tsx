'use client';

import React, { useState } from 'react';
import { FileText, CreditCard, CheckSquare, Upload, Search, ExternalLink, ChevronDown, ChevronUp } from 'lucide-react';
import { getCurrencySymbol } from '../types';
import { dsAdmissions } from '../deepseek-types';

interface AdmissionsTabProps {
  admissions: any[];
  college: any;
}

export default function AdmissionsTab({ admissions = [], college = {} }: AdmissionsTabProps) {
  //  DeepSeek admissions.json takes precedence over the legacy payload 
  const dsAdm = dsAdmissions(college);
  const adm = dsAdm || admissions[0] || {};
  const [openStep, setOpenStep] = useState<number | null>(null);

  //  Data extraction with no hardcoded fallbacks 
  const dsMerit = (dsAdm?.merit_selection_criteria || {}) as Record<string, any>;
  const dsExam = (level: string) => {
    const exam = dsMerit[level]?.entrance_exam;
    return typeof exam === 'string' && exam.trim() ? [exam.trim()] : [];
  };

  const ugTests: string[] = dsAdm
    ? (dsAdm.accepted_exams ?? dsExam('undergraduate'))
    : (adm.standardized_tests?.undergraduate || []);
  const pgTests: string[] = dsAdm
    ? dsExam('postgraduate')
    : (adm.standardized_tests?.postgraduate || []);
  const phdTests: string[] = dsAdm
    ? dsExam('doctoral')
    : (adm.standardized_tests?.phd || []);

  const importantDates: any[] = dsAdm?.important_dates ?? adm.important_dates ?? [];
  const processSteps: any[] = dsAdm?.admission_steps ?? adm.admission_process_steps ?? [];
  const mandatoryDocs: string[] = dsAdm?.documents_required ?? adm.mandatory_documents ?? [];
  const pgDocs: string[] = dsAdm ? [] : (adm.additional_documents_pg || []);
  const paymentMethods: string[] = dsAdm ? [] : (adm.payment_methods || []);
  const officialLinks: any = dsAdm
    ? {
        application_portal: dsAdm.application_portal,
        official_website: dsAdm.application_portal || college.website,
      }
    : (adm.official_links || {});

  const meritCriteria: any = dsAdm
    ? {
        undergraduate: dsMerit.undergraduate,
        postgraduate: dsMerit.postgraduate,
      }
    : (adm.merit_criteria || {});
  const ugMerit = meritCriteria.undergraduate || {};
  const pgMerit = meritCriteria.postgraduate || {};

  const collegeUrl = officialLinks.official_website || college.website || '';
  const admissionsUrl = officialLinks.admissions_page || (college.website ? `${college.website.replace(/\/$/, '')}/admission` : '');
  const applicationPortal = officialLinks.application_portal || admissionsUrl || collegeUrl;

  // Application fee — check all possible currency keys
  const rawAppFee = dsAdm?.application_fee
    || adm.application_fee || adm.application_fee_inr || adm.application_fee_usd || adm.application_fee_gbp || null;

  const parseFeeItems = (feeVal: any): { exam: string; amount: string; category?: string }[] => {
    if (!feeVal) return [];
    if (typeof feeVal === 'number') {
      return [{ exam: 'General Application', amount: `₹${feeVal.toLocaleString()}`, category: 'One-time, non-refundable' }];
    }
    const str = String(feeVal).trim();
    // Check if it's just a number string
    if (/^\d+$/.test(str)) {
      return [{ exam: 'General Application', amount: `₹${parseInt(str, 10).toLocaleString()}`, category: 'One-time, non-refundable' }];
    }
    // Parse semicolon or newline-separated exam fee clauses
    const parts = str.split(/[;\n]+/).map(p => p.trim()).filter(Boolean);
    const parsed: { exam: string; amount: string; category?: string }[] = [];
    
    for (const part of parts) {
      if (part.includes(':')) {
        const colonIdx = part.indexOf(':');
        const examName = part.substring(0, colonIdx).trim();
        const details = part.substring(colonIdx + 1).trim();
        parsed.push({
          exam: examName,
          amount: details,
          category: 'Standard Exam / Application Fee'
        });
      } else {
        parsed.push({
          exam: 'Application Fee',
          amount: part,
          category: 'One-time, non-refundable'
        });
      }
    }
    return parsed.length > 0 ? parsed : [{ exam: 'Application Fee', amount: str, category: 'One-time' }];
  };

  const parsedFees = parseFeeItems(rawAppFee);

  const proficiency = adm.english_proficiency || {};

  //  Colour palette for date steps 
  const dotColors = ['#070642', '#9a3197', '#3b82f6', '#f59e0b', '#10b981', '#ef4444', '#6366f1'];

  const stepIcons = [
    <FileText size={16} />, <Upload size={16} />, <CreditCard size={16} />,
    <Search size={16} />, <CheckSquare size={16} />, <FileText size={16} />,
    <Search size={16} />, <CheckSquare size={16} />
  ];

  return (
    <div className="tab-content" style={{ animation: 'fadeIn 0.3s ease', display: 'flex', flexDirection: 'column', gap: '30px' }}>

      {/*  Row 1: General Requirements & English Proficiency  */}
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))', gap: '24px' }}>

        {/* General Requirements */}
        {adm.general_requirements && (
          <div style={{ background: '#fff', borderRadius: '16px', padding: '24px', boxShadow: '0 4px 20px rgba(0,0,0,0.05)', border: '1px solid #e2e8f0' }}>
            <h3 style={{ fontSize: '18px', fontWeight: '700', color: '#070642', marginBottom: '16px' }}> General Requirements</h3>
            <p style={{ fontSize: '14px', lineHeight: '1.8', color: '#475569' }}>{adm.general_requirements}</p>
          </div>
        )}

        {/* English Proficiency */}
        {(proficiency.ielts_min || proficiency.toefl_min || proficiency.duolingo_min || proficiency.pte_min) && (
          <div style={{ background: '#fff', borderRadius: '16px', padding: '24px', boxShadow: '0 4px 20px rgba(0,0,0,0.05)', border: '1px solid #e2e8f0' }}>
            <h3 style={{ fontSize: '18px', fontWeight: '700', color: '#070642', marginBottom: '20px' }}> English Proficiency Minimums</h3>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(120px, 1fr))', gap: '16px' }}>
              {proficiency.ielts_min && (
                <div style={{ background: 'linear-gradient(135deg, #eef2ff, #fff)', borderRadius: '12px', padding: '16px', border: '1px solid #c7d2fe', textAlign: 'center' }}>
                  <div style={{ fontSize: '22px', fontWeight: '800', color: '#4338ca' }}>{proficiency.ielts_min}</div>
                  <div style={{ fontSize: '11px', color: '#64748b', fontWeight: '700', textTransform: 'uppercase', marginTop: 4 }}>IELTS</div>
                </div>
              )}
              {proficiency.toefl_min && (
                <div style={{ background: 'linear-gradient(135deg, #f0fdf4, #fff)', borderRadius: '12px', padding: '16px', border: '1px solid #bbf7d0', textAlign: 'center' }}>
                  <div style={{ fontSize: '22px', fontWeight: '800', color: '#15803d' }}>{proficiency.toefl_min}</div>
                  <div style={{ fontSize: '11px', color: '#64748b', fontWeight: '700', textTransform: 'uppercase', marginTop: 4 }}>TOEFL</div>
                </div>
              )}
              {proficiency.duolingo_min && (
                <div style={{ background: 'linear-gradient(135deg, #fefce8, #fff)', borderRadius: '12px', padding: '16px', border: '1px solid #fde68a', textAlign: 'center' }}>
                  <div style={{ fontSize: '22px', fontWeight: '800', color: '#b45309' }}>{proficiency.duolingo_min}</div>
                  <div style={{ fontSize: '11px', color: '#64748b', fontWeight: '700', textTransform: 'uppercase', marginTop: 4 }}>Duolingo</div>
                </div>
              )}
              {proficiency.pte_min && (
                <div style={{ background: 'linear-gradient(135deg, #fdf4ff, #fff)', borderRadius: '12px', padding: '16px', border: '1px solid #e9d5ff', textAlign: 'center' }}>
                  <div style={{ fontSize: '22px', fontWeight: '800', color: '#7c3aed' }}>{proficiency.pte_min}</div>
                  <div style={{ fontSize: '11px', color: '#64748b', fontWeight: '700', textTransform: 'uppercase', marginTop: 4 }}>PTE</div>
                </div>
              )}
            </div>
          </div>
        )}
      </div>

      {/*  Row 2: Standardized Tests  */}
      {(ugTests.length > 0 || pgTests.length > 0 || phdTests.length > 0) && (
        <div style={{ background: '#fff', borderRadius: '16px', padding: '24px', boxShadow: '0 4px 20px rgba(0,0,0,0.05)', border: '1px solid #e2e8f0' }}>
          <h3 style={{ fontSize: '18px', fontWeight: '700', color: '#070642', marginBottom: '20px' }}> Entrance Exams & Standardized Tests</h3>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))', gap: '20px' }}>
            {ugTests.length > 0 && (
              <div>
                <h4 style={{ fontSize: '12px', fontWeight: '700', color: '#070642', textTransform: 'uppercase', letterSpacing: '0.6px', borderBottom: '2px solid #070642', paddingBottom: '6px', marginBottom: '12px' }}>Undergraduate (UG)</h4>
                <ul style={{ paddingLeft: 0, listStyleType: 'none', margin: 0, display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  {ugTests.map((test: string, i: number) => (
                    <li key={i} style={{ display: 'flex', alignItems: 'flex-start', gap: '10px', fontSize: '13px', color: '#334155' }}>
                      <span style={{ width: 6, height: 6, borderRadius: '50%', background: '#070642', flexShrink: 0, marginTop: 6 }} />
                      {test}
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {pgTests.length > 0 && (
              <div>
                <h4 style={{ fontSize: '12px', fontWeight: '700', color: '#9a3197', textTransform: 'uppercase', letterSpacing: '0.6px', borderBottom: '2px solid #9a3197', paddingBottom: '6px', marginBottom: '12px' }}>Postgraduate (PG)</h4>
                <ul style={{ paddingLeft: 0, listStyleType: 'none', margin: 0, display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  {pgTests.map((test: string, i: number) => (
                    <li key={i} style={{ display: 'flex', alignItems: 'flex-start', gap: '10px', fontSize: '13px', color: '#334155' }}>
                      <span style={{ width: 6, height: 6, borderRadius: '50%', background: '#9a3197', flexShrink: 0, marginTop: 6 }} />
                      {test}
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {phdTests.length > 0 && (
              <div>
                <h4 style={{ fontSize: '12px', fontWeight: '700', color: '#0284c7', textTransform: 'uppercase', letterSpacing: '0.6px', borderBottom: '2px solid #0284c7', paddingBottom: '6px', marginBottom: '12px' }}>PhD / Research</h4>
                <ul style={{ paddingLeft: 0, listStyleType: 'none', margin: 0, display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  {phdTests.map((test: string, i: number) => (
                    <li key={i} style={{ display: 'flex', alignItems: 'flex-start', gap: '10px', fontSize: '13px', color: '#334155' }}>
                      <span style={{ width: 6, height: 6, borderRadius: '50%', background: '#0284c7', flexShrink: 0, marginTop: 6 }} />
                      {test}
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        </div>
      )}

      {/*  Row 3: Admission Process Steps (from backend)  */}
      {processSteps.length > 0 && (
        <div style={{ background: '#fff', borderRadius: '16px', padding: '24px', boxShadow: '0 4px 20px rgba(0,0,0,0.05)', border: '1px solid #e2e8f0' }}>
          <h3 style={{ fontSize: '18px', fontWeight: '700', color: '#070642', marginBottom: '24px' }}> Admission Process</h3>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(220px, 1fr))', gap: '16px' }}>
            {processSteps.map((step: any, i: number) => (
              <div key={i} style={{
                position: 'relative', background: '#f8fafc', borderRadius: '12px',
                border: `1px solid #e2e8f0`, padding: '20px 16px 16px',
                display: 'flex', flexDirection: 'column', gap: '8px',
                borderTop: `3px solid ${dotColors[i % dotColors.length]}`
              }}>
                <div style={{
                  position: 'absolute', top: '-12px', left: '14px',
                  width: '24px', height: '24px', borderRadius: '50%',
                  background: dotColors[i % dotColors.length], color: '#fff',
                  display: 'flex', alignItems: 'center', justifyContent: 'center',
                  fontSize: '11px', fontWeight: '800'
                }}>{step.step || i + 1}</div>
                <h4 style={{ fontSize: '13px', fontWeight: '700', color: '#070642', margin: 0 }}>{step.title}</h4>
                <p style={{ fontSize: '12px', color: '#64748b', lineHeight: '1.5', margin: 0 }}>{step.description}</p>
              </div>
            ))}
          </div>
        </div>
      )}

      {/*  Row 4: Merit Criteria (from backend)  */}
      {(Object.keys(ugMerit).length > 0 || Object.keys(pgMerit).length > 0) && (
        <div style={{ background: '#fff', borderRadius: '16px', padding: '24px', boxShadow: '0 4px 20px rgba(0,0,0,0.05)', border: '1px solid #e2e8f0' }}>
          <h3 style={{ fontSize: '18px', fontWeight: '700', color: '#070642', marginBottom: '20px' }}> Merit & Selection Criteria</h3>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))', gap: '20px' }}>
            {Object.entries(ugMerit).length > 0 && (
              <div>
                <h4 style={{ fontSize: '12px', fontWeight: '700', color: '#070642', textTransform: 'uppercase', borderBottom: '2px solid #e2e8f0', paddingBottom: '6px', marginBottom: '12px' }}>Undergraduate</h4>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  {Object.entries(ugMerit).map(([stream, criteria]: [string, any], i) => (
                    <div key={i} style={{ padding: '16px', border: '1px solid #e2e8f0', borderRadius: '8px', background: '#f8fafc' }}>
                      <h5 style={{ fontSize: '13px', fontWeight: '700', color: '#070642', margin: '0 0 8px', textTransform: 'capitalize' }}>
                        {stream === 'criteria' ? 'Eligibility Criteria' : stream}
                      </h5>
                      {typeof criteria === 'string' ? (
                        <p style={{ margin: 0, fontSize: '13px', lineHeight: '1.6', color: '#334155' }}>
                          {criteria}
                        </p>
                      ) : criteria && typeof criteria === 'object' ? (
                        Object.entries(criteria).map(([key, val]: [string, any]) => (
                          <div key={key} style={{ display: 'flex', justifyContent: 'space-between', fontSize: '12px', color: '#64748b', marginBottom: 4 }}>
                            <span style={{ textTransform: 'capitalize' }}>{key.replace(/_/g, ' ').replace(' weight', '')}</span>
                            <span style={{ fontWeight: '700', color: '#070642' }}>{val}%</span>
                          </div>
                        ))
                      ) : null}
                    </div>
                  ))}
                </div>
              </div>
            )}
            {Object.entries(pgMerit).length > 0 && (
              <div>
                <h4 style={{ fontSize: '12px', fontWeight: '700', color: '#9a3197', textTransform: 'uppercase', borderBottom: '2px solid #e9d5ff', paddingBottom: '6px', marginBottom: '12px' }}>Postgraduate</h4>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  {Object.entries(pgMerit).map(([stream, criteria]: [string, any], i) => (
                    <div key={i} style={{ padding: '16px', border: '1px solid #e9d5ff', borderRadius: '8px', background: '#fdf4ff' }}>
                      <h5 style={{ fontSize: '13px', fontWeight: '700', color: '#9a3197', margin: '0 0 8px', textTransform: 'capitalize' }}>
                        {stream === 'criteria' ? 'Eligibility Criteria' : stream}
                      </h5>
                      {typeof criteria === 'string' ? (
                        <p style={{ margin: 0, fontSize: '13px', lineHeight: '1.6', color: '#334155' }}>
                          {criteria}
                        </p>
                      ) : criteria && typeof criteria === 'object' ? (
                        Object.entries(criteria).map(([key, val]: [string, any]) => (
                          <div key={key} style={{ display: 'flex', justifyContent: 'space-between', fontSize: '12px', color: '#64748b', marginBottom: 4 }}>
                            <span style={{ textTransform: 'capitalize' }}>{key.replace(/_/g, ' ').replace(' weight', '')}</span>
                            <span style={{ fontWeight: '700', color: '#9a3197' }}>{val}%</span>
                          </div>
                        ))
                      ) : null}
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      {/*  Row 5: Important Dates Table (from backend)  */}
      {importantDates.length > 0 && (
        <section className="content-section">
          <h2 className="section-title">Important Dates & Deadlines</h2>
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: '40%' }}>Event / Admission Milestone</th>
                <th style={{ width: '25%' }}>Date / Schedule</th>
                <th>Description / Status</th>
              </tr>
            </thead>
            <tbody>
              {importantDates.map((item: any, i: number) => (
                <tr key={i}>
                  <td>{item.event || '-'}</td>
                  <td>
                    <span style={{ fontWeight: 600, color: item.date && item.date !== '-' ? 'var(--primary, #9a3197)' : 'inherit' }}>
                      {item.date || '-'}
                    </span>
                  </td>
                  <td>{item.description || '-'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      {/*  Row 6: Document Checklist (from backend)  */}
      {(mandatoryDocs.length > 0 || pgDocs.length > 0) && (
        <div style={{ background: '#fff', borderRadius: '16px', padding: '24px', boxShadow: '0 4px 20px rgba(0,0,0,0.05)', border: '1px solid #e2e8f0' }}>
          <h3 style={{ fontSize: '18px', fontWeight: '700', color: '#070642', marginBottom: '20px' }}> Document Checklist</h3>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))', gap: '24px' }}>
            {mandatoryDocs.length > 0 && (
              <div>
                <h4 style={{ fontSize: '13px', fontWeight: '700', color: '#070642', textTransform: 'uppercase', borderBottom: '2px solid #cbd5e1', paddingBottom: '8px', marginBottom: '14px', letterSpacing: '0.5px' }}>Mandatory Documents</h4>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  {mandatoryDocs.map((doc: string, i: number) => (
                    <label key={i} style={{ display: 'flex', alignItems: 'center', gap: '10px', fontSize: '13px', color: '#475569', cursor: 'pointer' }}>
                      <input type="checkbox" style={{ width: '15px', height: '15px', accentColor: '#070642', flexShrink: 0 }} />
                      {doc}
                    </label>
                  ))}
                </div>
              </div>
            )}
            {pgDocs.length > 0 && (
              <div>
                <h4 style={{ fontSize: '13px', fontWeight: '700', color: '#9a3197', textTransform: 'uppercase', borderBottom: '2px solid #e9d5ff', paddingBottom: '8px', marginBottom: '14px', letterSpacing: '0.5px' }}>Postgraduate Additions</h4>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  {pgDocs.map((doc: string, i: number) => (
                    <label key={i} style={{ display: 'flex', alignItems: 'center', gap: '10px', fontSize: '13px', color: '#475569', cursor: 'pointer' }}>
                      <input type="checkbox" style={{ width: '15px', height: '15px', accentColor: '#9a3197', flexShrink: 0 }} />
                      {doc}
                    </label>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      {/*  Row 7: Fees & Payment (from backend)  */}
      {(parsedFees.length > 0 || paymentMethods.length > 0 || applicationPortal || admissionsUrl || collegeUrl) && (
        <div style={{ background: '#fff', borderRadius: '16px', padding: '24px', boxShadow: '0 4px 20px rgba(0,0,0,0.05)', border: '1px solid #e2e8f0' }}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '20px', flexWrap: 'wrap', gap: '10px' }}>
            <h3 style={{ fontSize: '18px', fontWeight: '700', color: '#070642', margin: 0, display: 'flex', alignItems: 'center', gap: '8px' }}>
              <CreditCard size={20} color="#070642" />
              Application Fees & Official Portals
            </h3>
            <span style={{ fontSize: '12px', background: '#f1f5f9', color: '#64748b', padding: '4px 12px', borderRadius: '20px', fontWeight: '600' }}>
              One-Time &amp; Non-Refundable
            </span>
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))', gap: '20px' }}>
            {/* Parsed Application Fee Badges */}
            {parsedFees.length > 0 && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
                {parsedFees.map((item, idx) => (
                  <div
                    key={idx}
                    style={{
                      background: 'linear-gradient(135deg, #f8fafc 0%, #f1f5f9 100%)',
                      borderRadius: '12px',
                      padding: '16px 20px',
                      border: '1px solid #e2e8f0',
                      borderLeft: `4px solid ${idx % 2 === 0 ? '#070642' : '#9a3197'}`,
                      display: 'flex',
                      flexDirection: 'column',
                      gap: '4px',
                    }}
                  >
                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                      <span style={{ fontSize: '13px', fontWeight: '700', color: '#070642' }}>
                        {item.exam}
                      </span>
                      <span style={{ fontSize: '11px', color: '#64748b', fontWeight: '500' }}>
                        {item.category}
                      </span>
                    </div>
                    <span style={{ fontSize: '16px', fontWeight: '800', color: '#1e293b', marginTop: '2px', wordBreak: 'break-word', lineHeight: '1.4' }}>
                      {item.amount}
                    </span>
                  </div>
                ))}
              </div>
            )}

            {/* Quick Links & Payment Methods */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
              {/* Official Action Cards */}
              <div style={{ background: '#f8fafc', borderRadius: '12px', padding: '20px', border: '1px solid #e2e8f0', flex: 1 }}>
                <h4 style={{ fontSize: '13px', fontWeight: '700', color: '#475569', textTransform: 'uppercase', letterSpacing: '0.5px', marginBottom: '14px' }}>
                  Direct Online Portals
                </h4>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  {applicationPortal && (
                    <a
                      href={applicationPortal.startsWith('http') ? applicationPortal : `https://${applicationPortal}`}
                      target="_blank"
                      rel="noopener noreferrer"
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        padding: '10px 14px',
                        background: '#070642',
                        color: '#fff',
                        borderRadius: '8px',
                        fontSize: '13px',
                        fontWeight: '600',
                        textDecoration: 'none',
                        transition: 'opacity 0.2s ease',
                      }}
                    >
                      <span style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                        <ExternalLink size={14} /> Apply on Centralized Portal
                      </span>
                      <span style={{ fontSize: '11px', opacity: 0.8 }}>Online</span>
                    </a>
                  )}
                  {admissionsUrl && admissionsUrl !== applicationPortal && (
                    <a
                      href={admissionsUrl.startsWith('http') ? admissionsUrl : `https://${admissionsUrl}`}
                      target="_blank"
                      rel="noopener noreferrer"
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        padding: '10px 14px',
                        background: '#fff',
                        border: '1px solid #cbd5e1',
                        color: '#070642',
                        borderRadius: '8px',
                        fontSize: '13px',
                        fontWeight: '600',
                        textDecoration: 'none',
                      }}
                    >
                      <span style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                        <FileText size={14} /> Official Admissions Guidelines
                      </span>
                    </a>
                  )}
                  {collegeUrl && (
                    <a
                      href={collegeUrl.startsWith('http') ? collegeUrl : `https://${collegeUrl}`}
                      target="_blank"
                      rel="noopener noreferrer"
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px',
                        fontSize: '12px',
                        color: '#64748b',
                        textDecoration: 'none',
                        marginTop: '4px',
                      }}
                    >
                      <ExternalLink size={12} /> Visit {college.college_name || 'Institution'} Website
                    </a>
                  )}
                </div>
              </div>

              {/* Payment Methods */}
              {paymentMethods.length > 0 && (
                <div style={{ background: '#f8fafc', borderRadius: '12px', padding: '16px 20px', border: '1px solid #e2e8f0' }}>
                  <h4 style={{ fontSize: '12px', fontWeight: '700', color: '#64748b', textTransform: 'uppercase', marginBottom: '10px' }}>
                    Accepted Payment Channels
                  </h4>
                  <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
                    {paymentMethods.map((method: string, i: number) => (
                      <span key={i} style={{ fontSize: '11px', background: '#e0f2fe', color: '#0369a1', padding: '4px 10px', borderRadius: '20px', fontWeight: '700' }}>
                        {method}
                      </span>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Verified Admissions Data Sources */}
      {(() => {
        const sourcesList: Array<{ title: string; type: string; url: string }> = [];
        const seenUrls = new Set<string>();

        const addSource = (title?: string, type?: string, url?: string) => {
          if (!url || typeof url !== "string" || !url.trim()) return;
          const cleanUrl = url.trim();
          if (seenUrls.has(cleanUrl)) return;
          seenUrls.add(cleanUrl);
          sourcesList.push({
            title: title && title.trim() ? title.trim() : "Official Admissions Portal",
            type: type && type.trim() ? type.trim() : "Admissions Disclosure",
            url: cleanUrl.startsWith("http") ? cleanUrl : `https://${cleanUrl}`,
          });
        };

        // 1. Direct admission data sources
        const admSources = adm.data_sources || (college as any)?.admissions?.data_sources;
        if (Array.isArray(admSources)) {
          admSources.forEach((s: any) => {
            if (typeof s === "string") addSource("Admissions Portal", "Official Document", s);
            else if (s && typeof s === "object") addSource(s.title, s.type, s.url);
          });
        }

        // 2. Application portal / guidelines links
        if (adm.application_portal_url) {
          addSource("Centralized Admissions & Application Portal", "Online Portal", adm.application_portal_url);
        }
        if (adm.guidelines_pdf_url) {
          addSource("Official Admissions Brochure & Eligibility Guidelines", "Official Brochure", adm.guidelines_pdf_url);
        }

        // 3. College level sources
        if (Array.isArray((college as any)?.sources)) {
          (college as any).sources.forEach((s: any, idx: number) => {
            if (typeof s === "string") addSource(`Admissions Reference Source #${idx + 1}`, "Institutional Record", s);
            else if (s && typeof s === "object") addSource(s.title, s.type, s.url);
          });
        }

        // 4. College website
        const cSite = college?.website || (college as any)?.overview?.institutional_identity?.website;
        if (cSite) {
          addSource(`${college?.college_name || "Institution"} Official Website`, "Primary Portal", cSite);
        }

        if (sourcesList.length === 0) return null;

        return (
          <section className="content-section" style={{ marginTop: "24px" }}>
            <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 16 }}>
              <FileText style={{ width: 18, height: 18, color: "var(--primary, #9a3197)" }} />
              <h2 className="section-title" style={{ margin: 0 }}>
                Verified Admissions Sources & Official Portals
              </h2>
            </div>
            <table className="data-table">
              <thead>
                <tr>
                  <th>Document / Source Title</th>
                  <th>Category / Type</th>
                  <th>Official Verification Link</th>
                </tr>
              </thead>
              <tbody>
                {sourcesList.map((src, idx) => (
                  <tr key={idx}>
                    <td>
                      <strong>{src.title}</strong>
                    </td>
                    <td>
                      <span
                        style={{
                          display: "inline-block",
                          padding: "3px 10px",
                          borderRadius: "12px",
                          fontSize: "12px",
                          fontWeight: 700,
                          background: "var(--primary-light, #fef1fb)",
                          color: "var(--primary, #9a3197)",
                        }}
                      >
                        {src.type}
                      </span>
                    </td>
                    <td>
                      {(() => {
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
                      })()}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        );
      })()}

      {/* No data fallback */}
      {!adm.general_requirements && ugTests.length === 0 && importantDates.length === 0 && (
        <p style={{ textAlign: 'center', color: '#94a3b8', padding: '40px 0' }}>Admission details not yet available for this institution.</p>
      )}

    </div>
  );
}
