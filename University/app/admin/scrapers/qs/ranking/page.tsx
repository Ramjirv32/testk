'use client';

import AdminLayout from '@/components/admin/AdminLayout';
import QSAdminDashboard from '@/components/admin/QSAdminDashboard';

export default function QSRankingAdminPage() {
    return (
        <AdminLayout>
            <QSAdminDashboard kind="ranking" />
        </AdminLayout>
    );
}
