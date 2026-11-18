'use client';

import AdminLayout from '@/components/admin/AdminLayout';
import ConfigManagementDashboard from '@/components/admin/config/ConfigManagementDashboard';

export default function LLMConfigPage() {
    return (
        <AdminLayout>
            <ConfigManagementDashboard initialTab="llm" />
        </AdminLayout>
    );
}
