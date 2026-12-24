import { redirect } from 'next/navigation';

/**
 * The student dashboard moved to /student (dashboard) and /student/test
 * (the test-taking app). Old links and bookmarks land here, so forward
 * everything — including the former sub-routes — to the new home.
 */
export default function LegacyUserDashboardRedirect() {
    redirect('/student/test');
}
