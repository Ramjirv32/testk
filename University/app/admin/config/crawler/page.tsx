'use client';

import AdminLayout from '@/components/admin/AdminLayout';
import ConfigManagementDashboard from '@/components/admin/config/ConfigManagementDashboard';

export default function CrawlerConfigPage() {
    return (
        <AdminLayout>
            <ConfigManagementDashboard initialTab="crawler" />
        </AdminLayout>
    );
}
