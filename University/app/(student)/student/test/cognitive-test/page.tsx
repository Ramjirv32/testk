'use client';

import LoadingScreen from '@/components/LoadingScreen';
import { Suspense } from 'react';
import ExamPlayer from '@/components/student/ExamPlayer';

export default function ExamPage() {
    return (
        <Suspense fallback={<LoadingScreen />}>
            <ExamPlayer
                config={{
                    slug: 'cognitive',
                    title: 'Cognitive Ability Test',
                    subtitle: 'Numerical, Verbal, Logical, Abstract & Spatial Reasoning',
                    durationMins: 40,
                    totalQuestions: 60,
                    color: '#7c2579',
                    optionBase: 0,
                }}
            />
        </Suspense>
    );
}
