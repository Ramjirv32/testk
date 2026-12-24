'use client';

import LoadingScreen from '@/components/LoadingScreen';
import { Suspense } from 'react';
import ExamPlayer from '@/components/student/ExamPlayer';

export default function ExamPage() {
    return (
        <Suspense fallback={<LoadingScreen />}>
            <ExamPlayer
                config={{
                    slug: 'mbti',
                    title: 'MBTI Personality Assessment',
                    subtitle: 'Myers-Briggs 4-Dimension Personality Inventory',
                    durationMins: 45,
                    totalQuestions: 70,
                    color: '#9a3197',
                    optionBase: 1,
                }}
            />
        </Suspense>
    );
}
