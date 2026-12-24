'use client';

import LoadingScreen from '@/components/LoadingScreen';
import { Suspense } from 'react';
import ExamPlayer from '@/components/student/ExamPlayer';

export default function ExamPage() {
    return (
        <Suspense fallback={<LoadingScreen />}>
            <ExamPlayer
                config={{
                    slug: 'pescio',
                    title: 'PESCIO Interest Assessment',
                    subtitle: 'Practical, Enterprising, Social, Creative, Investigative & Organisational',
                    durationMins: 20,
                    totalQuestions: 36,
                    color: '#5e1c5c',
                    optionBase: 0,
                }}
            />
        </Suspense>
    );
}
