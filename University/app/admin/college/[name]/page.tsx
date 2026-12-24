'use client';

import { useEffect, useMemo, useState } from 'react';
import { useParams, useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import { API_URL, SERPER_API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface StatItem {
    category: string;
    value: number | string;
}

interface CollegeData {
    college_name: string;
    country: string;
    about: string;
    location: string;
    website?: string;
    established?: number | string;
    institution_type?: string;
    approval_status: string;
    student_statistics: StatItem[];
    additional_details?: StatItem[];
    summary?: string;
}

const STAT_LABELS: Record<string, string> = {
    total_students: 'Total students',
    undergraduate_students: 'Undergraduate students',
    postgraduate_students: 'Postgraduate students',
    phd_researchers: 'PhD researchers',
    full_time_students: 'Full-time students',
    part_time_students: 'Part-time students',
    international: 'International students',
    in_state: 'In-state students',
    out_of_state: 'Out-of-state students',
    male: 'Male',
    female: 'Female',
    male_percent: 'Male (%)',
    female_percent: 'Female (%)',
    total: 'Total',
    total_enrollment: 'Total enrollment',
    ug_students: 'Undergraduate students',
    pg_students: 'Postgraduate students',
    phd_students: 'PhD students',
    student_faculty_ratio: 'Student–faculty ratio',
    international_students_percent: 'International students (%)',
    acceptance_rate: 'Acceptance rate (%)',
    graduation_rate: 'Graduation rate (%)',
};

function humanizeStatKey(key: string): string {
    if (STAT_LABELS[key]) return STAT_LABELS[key];
    return key.replace(/[_-]+/g, ' ').replace(/\b\w/g, (letter) => letter.toUpperCase());
}

// The college pipeline stores two shapes for this field: the legacy flat array
// and the newer nested object. The admin editor only understood the array, so a
// nested record crashed the whole route on `.map`. Normalise both shapes here
// and let the renderer fall back to an explicit empty state.
function flattenStudentStatistics(value: unknown): StatItem[] {
    if (Array.isArray(value)) {
        return value.flatMap((item) => {
            if (!item || typeof item !== 'object') return [];
            const record = item as Record<string, unknown>;
            if (typeof record.category !== 'string' || !('value' in record)) return [];
            const raw = record.value;
            if (raw === null || raw === undefined || typeof raw === 'object') return [];
            return [{ category: record.category, value: raw as number | string }];
        });
    }
    if (!value || typeof value !== 'object') return [];
    const root = (value as Record<string, unknown>).data;
    if (!root || typeof root !== 'object') return [];

    const skipKeys = new Set([
        'data_sources', 'official_website', 'resolution_status', 'tab',
        'notes', 'note', 'sources', 'conflicts', 'partial_list', 'reason',
        'reporting_year', 'confidence', 'title', 'url', 'type', 'year',
    ]);
    const rows: StatItem[] = [];
    const seen = new Set<string>();

    const walk = (node: unknown, path: string[]) => {
        if (rows.length >= 60 || node === null || node === undefined) return;
        // History arrays repeat the scalar fields already shown below.
        if (Array.isArray(node)) return;
        if (typeof node === 'object') {
            for (const [key, child] of Object.entries(node as Record<string, unknown>)) {
                if (skipKeys.has(key.toLowerCase())) continue;
                walk(child, [...path, key]);
            }
            return;
        }
        if (typeof node !== 'number' && typeof node !== 'string') return;
        if (typeof node === 'string' && (!node.trim() || node.length > 80)) return;

        const parents = path.slice(0, -1).filter((part) => part !== 'student_demographics');
        const leaf = humanizeStatKey(path[path.length - 1] || 'value');
        const category = parents.length
            ? `${parents.map(humanizeStatKey).join(' – ')} – ${leaf}`
            : leaf;
        if (seen.has(category)) return;
        seen.add(category);
        rows.push({ category, value: node });
    };

    walk(root, []);
    return rows;
}

export default function AdminCollegeEditPage() {
    const { user, token, canAccessAdmin, isLoading: authLoading } = useAuth();
    const router = useRouter();
    const params = useParams();
    const collegeName = decodeURIComponent(params.name as string);

    const [collegeData, setCollegeData] = useState<CollegeData | null>(null);
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const [successMessage, setSuccessMessage] = useState('');
    const [isEditMode, setIsEditMode] = useState(false);
    const [attendanceOptions, setAttendanceOptions] = useState<{ id: string; name: string; status: string }[]>([]);
    const [attendanceIDs, setAttendanceIDs] = useState<string[]>([]);
    const [savingAttendance, setSavingAttendance] = useState(false);
    const [attendanceNotice, setAttendanceNotice] = useState('');

    const studentStats = useMemo(
        () => flattenStudentStatistics(collegeData?.student_statistics),
        [collegeData?.student_statistics]
    );
    const additionalDetails = useMemo(
        () => (Array.isArray(collegeData?.additional_details) ? collegeData.additional_details : []),
        [collegeData?.additional_details]
    );
    const statsAreEditable = Array.isArray(collegeData?.student_statistics);
    const additionalAreEditable = Array.isArray(collegeData?.additional_details);

    useEffect(() => {
        if (!authLoading && (!user || !canAccessAdmin())) {
            router.push('/admin/login');
        }
    }, [user, authLoading, canAccessAdmin, router]);

    useEffect(() => {
        if (token && canAccessAdmin()) {
            fetchCollegeDetails();
        }
    }, [token, collegeName]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        (async () => {
            try {
                const [typesRes, mapRes] = await Promise.all([
                    fetch(`${API_URL}/api/admin/attendances`, { credentials: 'include' }),
                    fetch(`${API_URL}/api/admin/college-attendance?college=${encodeURIComponent(collegeName)}`, { credentials: 'include' }),
                ]);
                if (typesRes.ok) {
                    const data = await typesRes.json();
                    setAttendanceOptions(Array.isArray(data?.attendances) ? data.attendances : []);
                }
                if (mapRes.ok) {
                    const data = await mapRes.json();
                    setAttendanceIDs(Array.isArray(data?.mapping?.attendance_ids) ? data.mapping.attendance_ids : []);
                }
            } catch { /* attendance is optional */ }
        })();
    }, [token, canAccessAdmin, collegeName]);

    const toggleAttendance = (id: string) => {
        setAttendanceIDs((current) => current.includes(id) ? current.filter((x) => x !== id) : [...current, id]);
    };

    const saveAttendance = async () => {
        setSavingAttendance(true);
        setAttendanceNotice('');
        try {
            const res = await fetch(`${API_URL}/api/admin/college-attendance`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ college_name: collegeName, attendance_ids: attendanceIDs }),
            });
            setAttendanceNotice(res.ok ? 'Attendance mapping saved.' : safeApiErrorMessage(res.status));
        } catch {
            setAttendanceNotice('Could not save the attendance mapping.');
        } finally {
            setSavingAttendance(false);
        }
    };

    const fetchCollegeDetails = async () => {
        try {
            setLoading(true);
            setError('');
            const response = await fetch(
                `${API_URL}/api/college-statistics?college_name=${encodeURIComponent(collegeName)}`,
                {
                credentials: 'include',
                    headers: {},
                }
            );
            if (!response.ok) {
                setError(safeApiErrorMessage(response.status));
            } else {
                const data = await response.json();
                setCollegeData(data);
            }
        } catch (err) {
            setError('Failed to fetch college data');
            console.error(err);
        } finally {
            setLoading(false);
        }
    };

    const handleSave = async () => {
        if (!collegeData) return;

        try {
            setSaving(true);
            setError('');
            setSuccessMessage('');

            const response = await fetch(`${API_URL}/api/admin/update-college`, {
                credentials: 'include',
                method: 'PUT',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify(collegeData),
            });

            if (response.ok) {
                setSuccessMessage('College updated successfully.');
                setIsEditMode(false);
                // Re-fetch authoritative data instead of a hard reload.
                fetchCollegeDetails();
            } else {
                setError(safeApiErrorMessage(response.status));

                window.scrollTo({ top: 0, behavior: 'smooth' });
            }
        } catch (err) {
            setError('Failed to save changes');
            console.error(err);
        } finally {
            setSaving(false);
        }
    };

    const updateStatValue = (index: number, newValue: string) => {
        if (!collegeData || !Array.isArray(collegeData.student_statistics)) return;

        const updatedStats = [...collegeData.student_statistics];
        const trimmed = newValue.trim();
        // Only a complete numeric string becomes a number; "12abc" stays text so
        // the value is never silently truncated on save.
        const numeric = /^-?\d+(\.\d+)?$/.test(trimmed) ? Number(trimmed) : NaN;
        updatedStats[index] = {
            ...updatedStats[index],
            value: Number.isNaN(numeric) ? newValue : numeric
        };

        setCollegeData({
            ...collegeData,
            student_statistics: updatedStats
        });
    };

    const updateAdditionalDetail = (index: number, newValue: string) => {
        if (!collegeData || !Array.isArray(collegeData.additional_details)) return;

        const updatedDetails = [...collegeData.additional_details];
        const trimmed = newValue.trim();
        const numeric = /^-?\d+(\.\d+)?$/.test(trimmed) ? Number(trimmed) : NaN;
        updatedDetails[index] = {
            ...updatedDetails[index],
            value: Number.isNaN(numeric) ? newValue : numeric
        };

        setCollegeData({
            ...collegeData,
            additional_details: updatedDetails
        });
    };

    if (authLoading || loading) {
        return (
            <AdminLayout>
                <div className="text-center py-5">
                    <div className="spinner-border" style={{ color: '#070642' }} role="status">
                        <span className="visually-hidden">Loading...</span>
                    </div>
                    <p className="mt-3 text-muted" style={{ fontSize: '13px' }}>Loading college details...</p>
                </div>
            </AdminLayout>
        );
    }

    if (!user || !canAccessAdmin()) {
        return null;
    }

    if (error && !collegeData) {
        return (
            <AdminLayout>
                <div className="alert alert-danger" role="alert">
                    {error}
                </div>
                <button
                    onClick={() => router.back()}
                    className="btn btn-secondary"
                >
                    ← Go Back
                </button>
            </AdminLayout>
        );
    }

    return (
        <AdminLayout>
            {}
            <div className="d-flex justify-content-between align-items-center mb-4">
                <div>
                    <h3 className="mb-1" style={{ color: '#070642', fontWeight: '700', fontSize: '24px' }}>
                        {isEditMode ? 'Edit College' : 'View College Details'}
                    </h3>
                    <p className="text-muted mb-0" style={{ fontSize: '13px' }}>
                        {collegeData?.college_name}
                    </p>
                </div>
                <div className="d-flex gap-2">
                    <button
                        onClick={() => router.back()}
                        className="btn btn-sm"
                        style={{
                            backgroundColor: '#6b7280',
                            color: 'white',
                            border: 'none',
                            padding: '8px 20px',
                            borderRadius: '6px',
                            fontSize: '13px',
                            fontWeight: '500'
                        }}
                    >
                        ← Back
                    </button>
                    {!isEditMode ? (
                        <>
                            <button
                                onClick={() => {
                                    setSuccessMessage('');
                                    setError('');
                                    fetchCollegeDetails();
                                }}
                                className="btn btn-sm"
                                disabled={loading}
                                style={{
                                    backgroundColor: '#10b981',
                                    color: 'white',
                                    border: 'none',
                                    padding: '8px 20px',
                                    borderRadius: '6px',
                                    fontSize: '13px',
                                    fontWeight: '500'
                                }}
                            >
                                <i className="fas fa-sync-alt me-2"></i>
                                Refresh
                            </button>
                            <button
                                onClick={() => setIsEditMode(true)}
                                className="btn btn-sm"
                                style={{
                                    backgroundColor: '#070642',
                                    color: 'white',
                                    border: 'none',
                                    padding: '8px 20px',
                                    borderRadius: '6px',
                                    fontSize: '13px',
                                    fontWeight: '500'
                                }}
                            >
                                <i className="fas fa-edit me-2"></i>
                                Edit
                            </button>
                        </>
                    ) : (
                        <>
                            <button
                                onClick={() => {
                                    if (confirm('Are you sure you want to cancel? All unsaved changes will be lost.')) {
                                        setIsEditMode(false);
                                        setError('');
                                        setSuccessMessage('');

                                        fetchCollegeDetails();
                                    }
                                }}
                                className="btn btn-sm"
                                disabled={saving}
                                style={{
                                    backgroundColor: '#ef4444',
                                    color: 'white',
                                    border: 'none',
                                    padding: '8px 20px',
                                    borderRadius: '6px',
                                    fontSize: '13px',
                                    fontWeight: '500'
                                }}
                            >
                                <i className="fas fa-times me-2"></i>
                                Cancel
                            </button>
                            <button
                                onClick={handleSave}
                                disabled={saving}
                                className="btn btn-sm"
                                style={{
                                    backgroundColor: '#10b981',
                                    color: 'white',
                                    border: 'none',
                                    padding: '8px 20px',
                                    borderRadius: '6px',
                                    fontSize: '13px',
                                    fontWeight: '500'
                                }}
                            >
                                {saving ? (
                                    <>
                                        <span className="spinner-border spinner-border-sm me-2" role="status" aria-hidden="true"></span>
                                        Saving...
                                    </>
                                ) : (
                                    <>
                                        <i className="fas fa-save me-2"></i>
                                        Save Changes
                                    </>
                                )}
                            </button>
                        </>
                    )}
                </div>
            </div>

            {}
            {successMessage && (
                <div className="alert alert-success alert-dismissible fade show" role="alert">
                    <i className="fas fa-check-circle me-2"></i>
                    {successMessage}
                    <div className="mt-2" style={{ fontSize: '12px', opacity: 0.9 }}>
                        <i className="fas fa-info-circle me-1"></i>
                        Cache has been invalidated and RabbitMQ will update it with fresh data from the database.
                    </div>
                    <button type="button" className="btn-close" onClick={() => setSuccessMessage('')}></button>
                </div>
            )}

            {}
            {error && (
                <div className="alert alert-danger alert-dismissible fade show" role="alert">
                    <i className="fas fa-exclamation-circle me-2"></i>
                    {error}
                    <button type="button" className="btn-close" onClick={() => setError('')}></button>
                </div>
            )}

            {collegeData && (
                <>
                    {}
                    <div className="card border-0 shadow-sm mb-4" style={{ borderRadius: '8px' }}>
                        <div className="card-body p-4">
                            <h5 className="mb-3" style={{ color: '#070642', fontWeight: '600' }}>Basic Information</h5>
                            <div className="row g-3">
                                <div className="col-md-6">
                                    <label className="form-label" style={{ fontSize: '13px', fontWeight: '500' }}>College Name</label>
                                    <input
                                        type="text"
                                        className="form-control"
                                        value={collegeData.college_name}
                                        disabled
                                        style={{ fontSize: '13px', backgroundColor: '#f9fafb' }}
                                    />
                                    <small className="text-muted" style={{ fontSize: '11px' }}>College name cannot be changed</small>
                                </div>
                                <div className="col-md-6">
                                    <label className="form-label" style={{ fontSize: '13px', fontWeight: '500' }}>Country</label>
                                    <input
                                        type="text"
                                        className="form-control"
                                        value={collegeData.country}
                                        onChange={(e) => setCollegeData({ ...collegeData, country: e.target.value })}
                                        disabled={!isEditMode}
                                        style={{ fontSize: '13px' }}
                                    />
                                </div>
                                <div className="col-md-4">
                                    <label className="form-label" style={{ fontSize: '13px', fontWeight: '500' }}>Institution Type</label>
                                    <input
                                        type="text"
                                        className="form-control"
                                        value={collegeData.institution_type || ''}
                                        onChange={(e) => setCollegeData({ ...collegeData, institution_type: e.target.value })}
                                        disabled={!isEditMode}
                                        style={{ fontSize: '13px' }}
                                    />
                                </div>
                                <div className="col-md-4">
                                    <label className="form-label" style={{ fontSize: '13px', fontWeight: '500' }}>Established</label>
                                    <input
                                        type="number"
                                        className="form-control"
                                        value={collegeData.established ?? ''}
                                        onChange={(e) => setCollegeData({ ...collegeData, established: e.target.value })}
                                        disabled={!isEditMode}
                                        style={{ fontSize: '13px' }}
                                    />
                                </div>
                                <div className="col-md-4">
                                    <label className="form-label" style={{ fontSize: '13px', fontWeight: '500' }}>Website</label>
                                    <input
                                        type="text"
                                        className="form-control"
                                        value={collegeData.website || ''}
                                        onChange={(e) => setCollegeData({ ...collegeData, website: e.target.value })}
                                        disabled={!isEditMode}
                                        style={{ fontSize: '13px' }}
                                    />
                                </div>
                                <div className="col-md-12">
                                    <label className="form-label" style={{ fontSize: '13px', fontWeight: '500' }}>Location</label>
                                    <input
                                        type="text"
                                        className="form-control"
                                        value={collegeData.location}
                                        onChange={(e) => setCollegeData({ ...collegeData, location: e.target.value })}
                                        disabled={!isEditMode}
                                        style={{ fontSize: '13px' }}
                                    />
                                </div>
                                <div className="col-md-12">
                                    <label className="form-label" style={{ fontSize: '13px', fontWeight: '500' }}>About</label>
                                    <textarea
                                        className="form-control"
                                        rows={4}
                                        value={collegeData.about || ''}
                                        onChange={(e) => setCollegeData({ ...collegeData, about: e.target.value })}
                                        disabled={!isEditMode}
                                        style={{ fontSize: '13px' }}
                                        placeholder="Enter detailed information about the college..."
                                    />
                                </div>
                                <div className="col-md-12">
                                    <label className="form-label" style={{ fontSize: '13px', fontWeight: '500' }}>Summary</label>
                                    <textarea
                                        className="form-control"
                                        rows={3}
                                        value={collegeData.summary || ''}
                                        onChange={(e) => setCollegeData({ ...collegeData, summary: e.target.value })}
                                        disabled={!isEditMode}
                                        style={{ fontSize: '13px' }}
                                        placeholder="Enter a brief summary..."
                                    />
                                </div>
                            </div>
                        </div>
                    </div>

                    {}
                    <div className="card border-0 shadow-sm mb-4" style={{ borderRadius: '8px' }}>
                        <div className="card-body p-4">
                            <h5 className="mb-3" style={{ color: '#070642', fontWeight: '600' }}>Student Statistics</h5>
                            {isEditMode && !statsAreEditable && (
                                <p className="text-muted" style={{ fontSize: '12px' }}>
                                    This record uses the newer nested statistics format. The values are shown read-only here.
                                </p>
                            )}
                            <div className="table-responsive">
                                <table className="table table-hover" style={{ fontSize: '13px' }}>
                                    <thead style={{ backgroundColor: '#f9fafb' }}>
                                        <tr>
                                            <th style={{ padding: '12px', fontWeight: '600' }}>Category</th>
                                            <th style={{ padding: '12px', fontWeight: '600' }}>Value</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {studentStats.length > 0 ? studentStats.map((stat, index) => (
                                            <tr key={`${stat.category}-${index}`}>
                                                <td style={{ padding: '12px', verticalAlign: 'middle' }}>{stat.category}</td>
                                                <td style={{ padding: '12px', verticalAlign: 'middle' }}>
                                                    {isEditMode && statsAreEditable ? (
                                                        <input
                                                            type="text"
                                                            className="form-control form-control-sm"
                                                            value={stat.value}
                                                            onChange={(e) => updateStatValue(index, e.target.value)}
                                                            style={{ fontSize: '13px', maxWidth: '200px' }}
                                                        />
                                                    ) : (
                                                        <span>{typeof stat.value === 'number' ? stat.value.toLocaleString() : stat.value}</span>
                                                    )}
                                                </td>
                                            </tr>
                                        )) : (
                                            <tr>
                                                <td colSpan={2} style={{ padding: '18px', textAlign: 'center', color: '#6b7280' }}>
                                                    No student statistics available for this college.
                                                </td>
                                            </tr>
                                        )}
                                    </tbody>
                                </table>
                            </div>
                        </div>
                    </div>

                    {}
                    {additionalDetails.length > 0 && (
                        <div className="card border-0 shadow-sm mb-4" style={{ borderRadius: '8px' }}>
                            <div className="card-body p-4">
                                <h5 className="mb-3" style={{ color: '#070642', fontWeight: '600' }}>Additional Details</h5>
                                <div className="table-responsive">
                                    <table className="table table-hover" style={{ fontSize: '13px' }}>
                                        <thead style={{ backgroundColor: '#f9fafb' }}>
                                            <tr>
                                                <th style={{ padding: '12px', fontWeight: '600' }}>Category</th>
                                                <th style={{ padding: '12px', fontWeight: '600' }}>Value</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {additionalDetails.map((detail, index) => (
                                                <tr key={index}>
                                                    <td style={{ padding: '12px', verticalAlign: 'middle' }}>{detail.category}</td>
                                                    <td style={{ padding: '12px', verticalAlign: 'middle' }}>
                                                        {isEditMode && additionalAreEditable ? (
                                                            <input
                                                                type="text"
                                                                className="form-control form-control-sm"
                                                                value={detail.value}
                                                                onChange={(e) => updateAdditionalDetail(index, e.target.value)}
                                                                style={{ fontSize: '13px', maxWidth: '200px' }}
                                                            />
                                                        ) : (
                                                            <span>{typeof detail.value === 'number' ? detail.value.toLocaleString() : detail.value}</span>
                                                        )}
                                                    </td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                            </div>
                        </div>
                    )}

                    <div className="card border-0 shadow-sm mb-4" style={{ borderRadius: '8px' }}>
                        <div className="card-body p-4">
                            <div className="d-flex justify-content-between align-items-center mb-3">
                                <div>
                                    <h5 className="mb-1" style={{ color: '#070642', fontWeight: '600' }}>Attendance</h5>
                                    <p className="text-muted mb-0" style={{ fontSize: 12 }}>
                                        Modes offered by this college; shown in the student shortlist.
                                    </p>
                                </div>
                                <button type="button" className="btn btn-primary btn-sm" onClick={() => void saveAttendance()} disabled={savingAttendance}>
                                    {savingAttendance ? 'Saving…' : 'Save Mapping'}
                                </button>
                            </div>
                            {attendanceNotice && <div className="alert alert-info py-2">{attendanceNotice}</div>}
                            {attendanceOptions.length === 0 ? (
                                <div className="text-muted" style={{ fontSize: 13 }}>
                                    No attendance options yet. Add them in <a href="/admin/attendance">Attendance</a>.
                                </div>
                            ) : (
                                <div className="d-flex flex-wrap gap-3">
                                    {attendanceOptions.filter((o) => o.status !== 'inactive').map((option) => (
                                        <div className="form-check" key={option.id}>
                                            <input
                                                className="form-check-input"
                                                type="checkbox"
                                                id={`college-attendance-${option.id}`}
                                                checked={attendanceIDs.includes(option.id)}
                                                onChange={() => toggleAttendance(option.id)}
                                            />
                                            <label className="form-check-label" htmlFor={`college-attendance-${option.id}`}>
                                                {option.name}
                                            </label>
                                        </div>
                                    ))}
                                </div>
                            )}
                        </div>
                    </div>
                </>
            )}
        </AdminLayout>
    );
}
