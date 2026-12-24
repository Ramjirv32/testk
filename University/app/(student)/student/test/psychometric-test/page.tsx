'use client';

import LoadingScreen from '@/components/LoadingScreen';
import { Suspense } from 'react';
import ExamPlayer from '@/components/student/ExamPlayer';

export default function ExamPage() {
    return (
        <Suspense fallback={<LoadingScreen />}>
            <ExamPlayer
                config={{
                    slug: 'psychometric',
                    title: 'Psychometric Assessment',
                    subtitle: 'Cognitive, Emotional & Behavioural Tendencies',
                    durationMins: 10,
                    totalQuestions: 15,
                    color: '#b655b3',
                    optionBase: 1,
                }}
            />
        </Suspense>
    );
}
