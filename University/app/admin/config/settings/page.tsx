'use client';

import AdminLayout from '@/components/admin/AdminLayout';
import ConfigManagementDashboard from '@/components/admin/config/ConfigManagementDashboard';

export default function SettingsConfigPage() {
    return (
        <AdminLayout>
            <ConfigManagementDashboard initialTab="settings" />
        </AdminLayout>
    );
}
