import { Suspense } from 'react';
import LoadingScreen from '@/components/LoadingScreen';
import TestResultsClient from './TestResultsClient';

export default function TestResultsPage() {
    return (
        <Suspense fallback={<LoadingScreen label="Loading results" />}>
            <TestResultsClient />
        </Suspense>
    );
}
