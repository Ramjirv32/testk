'use client';

import AdminLayout from '@/components/admin/AdminLayout';
import ConfigManagementDashboard from '@/components/admin/config/ConfigManagementDashboard';

export default function WorkersConfigPage() {
    return (
        <AdminLayout>
            <ConfigManagementDashboard initialTab="workers" />
        </AdminLayout>
    );
}
