'use client';

import AdminLayout from '@/components/admin/AdminLayout';
import CollegesAdminDashboard from '@/components/admin/CollegesAdminDashboard';

export default function CollegesAdminPage() {
    return (
        <AdminLayout>
            <CollegesAdminDashboard />
        </AdminLayout>
    );
}
