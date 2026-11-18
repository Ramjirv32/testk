'use client';

import AdminLayout from '@/components/admin/AdminLayout';
import QSAdminDashboard from '@/components/admin/QSAdminDashboard';

export default function QSDirectoryAdminPage() {
    return (
        <AdminLayout>
            <QSAdminDashboard kind="directory" />
        </AdminLayout>
    );
}
