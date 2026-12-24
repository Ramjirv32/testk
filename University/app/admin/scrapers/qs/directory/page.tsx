import { redirect } from 'next/navigation';

/** The QS directory admin view was merged into the ranking data table. */
export default function QSDirectoryAdminPage() {
    redirect('/admin/scrapers/qs/ranking');
}
