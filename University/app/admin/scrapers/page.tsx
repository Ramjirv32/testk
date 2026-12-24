import { redirect } from 'next/navigation';

export default function ScrapersIndexPage() {
    redirect('/admin/scrapers/qs/ranking');
}
