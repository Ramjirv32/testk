'use client';

import React, { useState } from 'react';
import { Building2, ChevronLeft, ChevronRight } from 'lucide-react';
import { CollegeData } from '../types';

interface DepartmentsTabProps {
  college: CollegeData;
  richDepartments?: any[];
  departmentsFile?: any;
}

export default function DepartmentsTab({ college, richDepartments = [], departmentsFile }: DepartmentsTabProps) {
  // Use rich departments if available, else format raw string departments
  let rawDepts: any[] = [];
  if (Array.isArray(college?.departments)) {
    rawDepts = college.departments;
  } else if (college?.departments && typeof college.departments === 'object') {
    const obj = college.departments as any;
    if (Array.isArray(obj.items)) {
      rawDepts = obj.items.map((it: any) => it.name || it);
    } else if (Array.isArray(obj.departments)) {
      rawDepts = obj.departments;
    }
  }
  // departments.json stores the hierarchy under `organization` as arrays:
  // [name, type, parent, website]. Accept that shape as well as the richer
  // object form used by older imports.
  const orgFromFile =
    (college as any)?.files?.['departments.json']?.organization ||
    departmentsFile?.organization ||
    (college as any)?.departments_file?.organization;
  const fallbackRich = Array.isArray(orgFromFile)
    ? orgFromFile.map((row: any) => {
      if (Array.isArray(row)) {
        return {
          name: String(row[0] || ''),
          tier: String(row[1] || ''),
          parent: row[2] ?? null,
          website: String(row[3] || ''),
        };
      }
      return row;
    })
    : [];
  const deptSource = fallbackRich.length > 0
    ? fallbackRich.map((org: any) => {
      const rich = (richDepartments || []).find(
        (d: any) => String(d?.name || '').trim().toLowerCase() === String(org?.name || '').trim().toLowerCase(),
      );
      return { ...(rich || {}), ...org };
    })
    : (Array.isArray(richDepartments) ? richDepartments : []);

  const displayDepts = Array.isArray(deptSource) && deptSource.length > 0
    ? deptSource.map((d: any) => ({
      unit_id: d.unit_id || `DEP-${d.name || ''}`,
      name: d.name || String(d),
      slug: (d.slug || String(d.name || d)).toLowerCase().replace(/[^a-z0-9]+/g, '-'),
      tier: d.tier || d.type || 'DEPARTMENT',
      website: d.website || d.url || '',
      hod_name: d.hod_name || 'not_available',
      established_year: d.established_year || 'not_available',
      faculty_count: d.faculty_count || 'not_available',
      student_strength: d.student_strength || 'not_available'
    }))
    : Array.isArray(rawDepts)
      ? rawDepts.map((d, index) => {
        const dName = typeof d === 'string' ? d : (d?.name ? String(d.name) : String(d));
        return {
          unit_id: `DEP-${index + 1}`,
          name: dName,
          slug: dName.toLowerCase().replace(/[^a-z0-9]+/g, '-'),
          tier: 'DEPARTMENT',
          website: '',
          hod_name: 'not_available',
          established_year: 'not_available',
          faculty_count: 'not_available',
          student_strength: 'not_available'
        };
      })
      : [];

  // Pagination state
  const [currentPage, setCurrentPage] = useState(1);
  const itemsPerPage = 10;
  const totalPages = Math.ceil(displayDepts.length / itemsPerPage);

  const startIndex = (currentPage - 1) * itemsPerPage;
  const paginatedDepts = displayDepts.slice(startIndex, startIndex + itemsPerPage);

  const formatDeptValue = (val: any): string => {
    if (val === null || val === undefined || val === "" || val === 0 || val === -1) return "-";
    const s = String(val).trim();
    const lower = s.toLowerCase();
    if (
      lower === "not available in supplied information" ||
      lower === "not stated in provided information" ||
      lower === "not available" ||
      lower === "not_available" ||
      lower === "not ranked" ||
      lower === "not_ranked" ||
      lower === "n/a" ||
      lower === "na" ||
      lower === "null" ||
      lower === "undefined"
    ) {
      return "-";
    }
    return s;
  };

  const estYear = college.established && college.established > 0 ? String(college.established) : "-";
  const facultyCount = college.faculty_staff_detail?.total_faculty || college.faculty_staff || "-";
  const rawTotStudents = college.student_statistics_detail?.total_enrollment || college.student_history?.student_count_comparison_last_3_years?.[0]?.total_enrolled;
  const totalStudents = rawTotStudents && Number(rawTotStudents) > 0 ? Number(rawTotStudents).toLocaleString('en-IN') : "-";

  return (
    <div className="tab-content" style={{ animation: 'fadeIn 0.3s ease' }}>

      {/* College Title Header */}
      <div style={{ marginBottom: '24px' }}>
        <h1 style={{ fontSize: '28px', fontWeight: '800', color: '#070642', margin: 0 }}>
          {college.college_name}
        </h1>
      </div>

      {/* Row of 4 Key Stats Cards */}
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: '15px', marginBottom: '30px' }}>
        {/* Card 1 */}
        <div style={{ background: '#fff', padding: '20px', borderRadius: '12px', border: '1px solid #e2e8f0', boxShadow: '0 2px 10px rgba(0,0,0,0.05)', textAlign: 'center' }}>
          <span style={{ fontSize: '12px', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.5px', fontWeight: '700', display: 'block', marginBottom: '6px' }}>Total Departments</span>
          <span style={{ fontSize: '24px', fontWeight: '800', color: '#070642' }}>{displayDepts.length}</span>
        </div>
        {/* Card 2 */}
        <div style={{ background: '#fff', padding: '20px', borderRadius: '12px', border: '1px solid #e2e8f0', boxShadow: '0 2px 10px rgba(0,0,0,0.05)', textAlign: 'center' }}>
          <span style={{ fontSize: '12px', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.5px', fontWeight: '700', display: 'block', marginBottom: '6px' }}>Establishment</span>
          <span style={{ fontSize: '24px', fontWeight: '800', color: '#070642' }}>{estYear}</span>
        </div>
        {/* Card 3 */}
        <div style={{ background: '#fff', padding: '20px', borderRadius: '12px', border: '1px solid #e2e8f0', boxShadow: '0 2px 10px rgba(0,0,0,0.05)', textAlign: 'center' }}>
          <span style={{ fontSize: '12px', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.5px', fontWeight: '700', display: 'block', marginBottom: '6px' }}>Number of Faculty</span>
          <span style={{ fontSize: '24px', fontWeight: '800', color: '#070642' }}>{facultyCount}</span>
        </div>
        {/* Card 4 */}
        <div style={{ background: '#fff', padding: '20px', borderRadius: '12px', border: '1px solid #e2e8f0', boxShadow: '0 2px 10px rgba(0,0,0,0.05)', textAlign: 'center' }}>
          <span style={{ fontSize: '12px', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.5px', fontWeight: '700', display: 'block', marginBottom: '6px' }}>Student Strength</span>
          <span style={{ fontSize: '24px', fontWeight: '800', color: '#070642' }}>{totalStudents}</span>
        </div>
      </div>

      {/* Grid of Department Cards */}


      {/* DEPARTMENT PROFILES (Detailed View) Table */}
      <section className="content-section" style={{ background: '#fff', borderRadius: '16px', padding: '24px', boxShadow: '0 4px 20px rgba(0,0,0,0.05)', border: '1px solid #e2e8f0' }}>
        <h2 className="section-title" style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '20px' }}>
          <span style={{ fontSize: '24px' }}></span> DEPARTMENT PROFILES (Detailed View)
        </h2>

        <div style={{ overflowX: 'auto', borderRadius: '12px', border: '1px solid #cbd5e1' }}>
          <table style={{ width: '100%', borderCollapse: 'collapse', minWidth: '800px' }}>
            <thead>
              <tr style={{ background: '#070642', color: '#fff', textAlign: 'left' }}>
                <th style={{ padding: '16px 20px', fontSize: '14px', fontWeight: '700' }}>Department Name</th>
                <th style={{ padding: '16px 20px', fontSize: '14px', fontWeight: '700' }}>Type</th>
                <th style={{ padding: '16px 20px', fontSize: '14px', fontWeight: '700' }}>HOD</th>
                <th style={{ padding: '16px 20px', fontSize: '14px', fontWeight: '700' }}>Establishment Year</th>
                <th style={{ padding: '16px 20px', fontSize: '14px', fontWeight: '700' }}>Number of Faculty</th>
                <th style={{ padding: '16px 20px', fontSize: '14px', fontWeight: '700' }}>Student Strength</th>
                <th style={{ padding: '16px 20px', fontSize: '14px', fontWeight: '700' }}>Website</th>
              </tr>
            </thead>
            <tbody>
              {paginatedDepts.length > 0 ? (
                paginatedDepts.map((dept, index) => {
                  return (
                    <tr
                      key={dept.unit_id || index}
                      style={{
                        background: index % 2 === 0 ? '#fff' : '#f8fafc',
                        borderBottom: '1px solid #e2e8f0',
                        transition: 'background-color 0.2s'
                      }}
                    >
                      <td style={{ padding: '16px 20px', fontSize: '14px', fontWeight: '600', color: '#1e293b' }}>{dept.name}</td>
                      <td style={{ padding: '16px 20px', fontSize: '14px', color: '#475569', textTransform: 'capitalize' }}>{formatDeptValue(dept.tier)}</td>
                      <td style={{ padding: '16px 20px', fontSize: '14px', color: '#475569' }}>{formatDeptValue(dept.hod_name)}</td>
                      <td style={{ padding: '16px 20px', fontSize: '14px', color: '#475569' }}>{formatDeptValue(dept.established_year)}</td>
                      <td style={{ padding: '16px 20px', fontSize: '14px', color: '#475569' }}>{formatDeptValue(dept.faculty_count)}</td>
                      <td style={{ padding: '16px 20px', fontSize: '14px', color: '#1e293b', fontWeight: '600' }}>{formatDeptValue(dept.student_strength)}</td>
                      <td style={{ padding: '16px 20px', fontSize: '14px' }}>
                        {dept.website ? (
                          <a href={dept.website.startsWith('http') ? dept.website : `https://${dept.website}`} target="_blank" rel="noopener noreferrer" style={{ color: '#9a3197', fontWeight: 600 }}>
                            Visit
                          </a>
                        ) : '-'}
                      </td>
                    </tr>
                  );
                })
              ) : (
                <tr>
                  <td colSpan={7} style={{ padding: '30px', textAlign: 'center', color: '#64748b', fontStyle: 'italic' }}>
                    No departments available.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>

        {/* Pagination Controls */}
        {totalPages > 1 && (
          <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', gap: '15px', marginTop: '24px' }}>
            <button
              onClick={() => setCurrentPage(prev => Math.max(prev - 1, 1))}
              disabled={currentPage === 1}
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                justifyContent: 'center',
                width: '36px',
                height: '36px',
                borderRadius: '8px',
                border: '1px solid #cbd5e1',
                background: '#fff',
                color: '#475569',
                cursor: currentPage === 1 ? 'not-allowed' : 'pointer',
                opacity: currentPage === 1 ? 0.5 : 1,
                transition: 'all 0.2s'
              }}
            >
              <ChevronLeft size={18} />
            </button>

            <div style={{ display: 'flex', gap: '6px' }}>
              {Array.from({ length: totalPages }, (_, i) => i + 1).map(page => (
                <button
                  key={page}
                  onClick={() => setCurrentPage(page)}
                  style={{
                    display: 'inline-flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    width: '36px',
                    height: '36px',
                    borderRadius: '8px',
                    border: '1px solid',
                    borderColor: currentPage === page ? '#070642' : '#cbd5e1',
                    background: currentPage === page ? '#070642' : '#fff',
                    color: currentPage === page ? '#fff' : '#475569',
                    fontWeight: '700',
                    fontSize: '14px',
                    cursor: 'pointer',
                    transition: 'all 0.2s'
                  }}
                >
                  {page}
                </button>
              ))}
            </div>

            <button
              onClick={() => setCurrentPage(prev => Math.min(prev + 1, totalPages))}
              disabled={currentPage === totalPages}
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                justifyContent: 'center',
                width: '36px',
                height: '36px',
                borderRadius: '8px',
                border: '1px solid #cbd5e1',
                background: '#fff',
                color: '#475569',
                cursor: currentPage === totalPages ? 'not-allowed' : 'pointer',
                opacity: currentPage === totalPages ? 0.5 : 1,
                transition: 'all 0.2s'
              }}
            >
              <ChevronRight size={18} />
            </button>
          </div>
        )}
      </section>

    </div>
  );
}
