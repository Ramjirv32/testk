/* eslint-disable @typescript-eslint/no-explicit-any */
'use client';

import React from 'react';
import dynamic from 'next/dynamic';
import type { GenerativeUIProps } from './generative/GenerativeUIContainer';

const CollegeCopilotRuntime = dynamic(() => import('./CollegeCopilotRuntime'), {
  ssr: false,
  loading: () => null,
});

interface CollegeCopilotProviderProps {
  collegeData: any;
  files?: Record<string, any>;
  children: React.ReactNode;
  onAddGenerativeView?: (view: GenerativeUIProps) => void;
}

export default function CollegeCopilotProvider({
  collegeData,
  files,
  children,
  onAddGenerativeView,
}: CollegeCopilotProviderProps) {
  return (
    <>
      {children}
      <CollegeCopilotRuntime
        collegeData={collegeData}
        files={files}
        onAddGenerativeView={onAddGenerativeView}
      />
    </>
  );
}
