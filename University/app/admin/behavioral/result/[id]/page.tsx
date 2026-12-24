'use client';

import { useEffect, useState } from 'react';
import { useParams, useRouter } from 'next/navigation';
import Link from 'next/link';
import AdminLayout from '@/components/admin/AdminLayout';
import { useAuth } from '@/contexts/AuthContext';
import { API_URL } from '@/lib/config';
import { formatAdminDateTime } from '@/lib/admin-time';
import { notifyAdminToast } from '@/lib/admin-toast';
import { adminFetch, AdminApiError } from '@/lib/admin-api';

interface BehavioralAnswer {
  question_id: number;
  question: string;
  selected_option: number;
}

interface BehavioralResult {
  id: string;
  user_id: string;
  user_name: string;
  user_email: string;
  age: number;
  student_type: string;
  total_score: number;
  max_score: number;
  percentage: number;
  interpretation: string;
  total_time_spent: number;
  completed_at: string;
  answers: BehavioralAnswer[];
}

export default function BehavioralResultDetailPage() {
  const params = useParams<{ id: string }>();
  const router = useRouter();
  const { user, token, isLoading, canAccessAdmin } = useAuth();
  const [result, setResult] = useState<BehavioralResult | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!isLoading && (!user || !canAccessAdmin())) {
      router.replace('/login');
      return;
    }
    if (!canAccessAdmin() || !token || !params.id) return;

    let active = true;
    const loadResult = async () => {
      setLoading(true);
      try {
        const response = await adminFetch(`${API_URL}/api/admin/behavioral/result/${encodeURIComponent(params.id)}`, {
          headers: {},
        });

        const data = await response.json() as { result?: BehavioralResult };
        if (active) setResult(data.result ?? null);
      } catch (error) {
        notifyAdminToast(error instanceof AdminApiError ? error.message : 'Could not load this Behavioral result. Please try again.');
        router.replace('/admin/behavioral');
      } finally {
        if (active) setLoading(false);
      }
    };
    void loadResult();
    return () => { active = false; };
  }, [isLoading, user, token, canAccessAdmin, params.id, router]);

  return (
    <AdminLayout>
      {loading || !result ? (
        <div className="text-center py-5" aria-busy="true">
          <div className="spinner-border" role="status"><span className="visually-hidden">Loading...</span></div>
        </div>
      ) : (
        <>
          <div className="card border-0 shadow-sm mb-4" style={{ background: 'linear-gradient(135deg, #7c3aed 0%, #5b21b6 100%)', color: 'white', borderRadius: '8px' }}>
            <div className="card-body d-flex justify-content-between align-items-center gap-3">
              <div>
                <h1 className="h4 mb-1">Behavioral Test Result</h1>
                <p className="mb-0 opacity-75">{result.user_name} · {result.user_email}</p>
              </div>
              <Link href="/admin/behavioral" className="btn btn-light btn-sm">Back to Behavioral</Link>
            </div>
          </div>
          <section className="card border-0 shadow-sm mb-4">
            <div className="card-body">
              <h2 className="h5">Student summary</h2>
              <p className="mb-1">Age: {result.age} · Student type: {result.student_type}</p>
              <p className="mb-1">Score: {result.total_score}/{result.max_score} ({result.percentage}%)</p>
              <p className="mb-1">Time: {result.total_time_spent} seconds</p>
              <p className="mb-0">Completed: {formatAdminDateTime(result.completed_at)}</p>
              <p className="mt-3 mb-0">{result.interpretation}</p>
            </div>
          </section>
          <section className="card border-0 shadow-sm">
            <div className="card-body">
              <h2 className="h5 mb-3">Answers</h2>
              <div className="table-responsive">
                <table className="table table-hover">
                  <thead><tr><th>Question</th><th>Response</th></tr></thead>
                  <tbody>
                    {result.answers?.length ? result.answers.map((answer) => (
                      <tr key={answer.question_id}>
                        <td>{answer.question}</td>
                        <td>{answer.selected_option}</td>
                      </tr>
                    )) : <tr><td colSpan={2} className="text-center text-muted">No answer details available.</td></tr>}
                  </tbody>
                </table>
              </div>
            </div>
          </section>
        </>
      )}
    </AdminLayout>
  );
}
