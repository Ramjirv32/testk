'use client';

import AdminLayout from '@/components/admin/AdminLayout';
import QSEnginePanel from '@/components/admin/QSEnginePanel';
import QSRankingData from '@/components/admin/QSRankingData';

export default function QSRankingAdminPage() {
    return (
        <AdminLayout>
            <QSEnginePanel kind="ranking" />
            <QSRankingData />
        </AdminLayout>
    );
}
