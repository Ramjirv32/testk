'use client';

import LoadingScreen from '@/components/LoadingScreen';
import { Suspense } from 'react';
import ExamPlayer from '@/components/student/ExamPlayer';

export default function ExamPage() {
    return (
        <Suspense fallback={<LoadingScreen />}>
            <ExamPlayer
                config={{
                    slug: 'behavioral',
                    title: 'Behavioral Assessment',
                    subtitle: 'Focus, Emotional Regulation & Social Interaction',
                    durationMins: 10,
                    totalQuestions: 15,
                    color: '#c57cc2',
                    optionBase: 1,
                }}
            />
        </Suspense>
    );
}
