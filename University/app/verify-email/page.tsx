'use client';

import { Suspense } from 'react';
import LoadingScreen from '@/components/LoadingScreen';
import VerifyEmailClient from './VerifyEmailClient';

export default function VerifyEmailPage() {
    return (
        <Suspense fallback={<LoadingScreen label="Loading verification" />}>
            <VerifyEmailClient />
        </Suspense>
    );
}
