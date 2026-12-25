import HomeHero from '@/components/home/HomeHero';
import FindYourFitSection from '@/components/home/FindYourFitSection';
import BlogsSection from '@/components/home/BlogsSection';
import DontSettleSection from '@/components/home/DontSettleSection';
import RankingSection from '@/components/home/RankingSection';
import AboutSection from '@/components/home/AboutSection';
import SubjectsSection from '@/components/home/SubjectsSection';

const HOME_BLOGS = [
  {
    id: 1,
    slug: 'university-rankings-influence-study-abroad',
    title: 'Top Universities in the World 2025 | Study Abroad Guide',
    description: 'Discover the best universities around the world',
    image: '/images/blog-1.jpg',
  },
  {
    id: 2,
    slug: 'ai-machine-learning-transforming-education',
    title: 'Popular Universities in the World 2025 | Study Abroad Tips',
    description: 'Everything you need to know about studying abroad',
    image: '/images/blog-2.jpg',
  },
  {
    id: 3,
    slug: 'best-medical-colleges-world-admission',
    title: 'Best Medical Colleges in the World | Admission Info',
    description: 'Plan your career with expert guidance',
    image: '/images/blog-3.jpg',
  },
  {
    id: 4,
    slug: 'top-engineering-universities-worldwide',
    title: 'Engineering Universities for International Students 2025',
    description: 'Explore top engineering programs globally',
    image: '/images/blog-1.jpg',
  },
  {
    id: 5,
    slug: 'business-schools-global-mba-rankings',
    title: 'Business School Rankings & MBA Programs Worldwide',
    description: 'Find the perfect MBA program for your career',
    image: '/images/blog-2.jpg',
  },
  {
    id: 6,
    slug: 'computer-science-best-universities',
    title: 'Study Abroad Scholarships & Financial Aid Guide',
    description: 'Complete guide to funding your international education',
    image: '/images/blog-3.jpg',
  },
  {
    id: 7,
    slug: 'law-schools-excellence-international',
    title: 'IELTS & TOEFL Preparation Tips for University Admission',
    description: 'Master English language exams for university entry',
    image: '/images/blog-1.jpg',
  },
  {
    id: 8,
    slug: 'psychology-social-sciences-programs',
    title: 'Student Visa Requirements for Popular Destinations',
    description: 'Complete visa documentation guide by country',
    image: '/images/blog-2.jpg',
  },
  {
    id: 9,
    slug: 'global-education-trends-2025',
    title: 'Campus Life & Student Experience at World Universities',
    description: 'What to expect as an international student',
    image: '/images/blog-3.jpg',
  },
];

/**
 * Server-rendered home page shell.
 *
 * Only the search modal + interactive pie chart live in the client bundle
 * (HomeHero); the static marketing sections render on the server as HTML so
 * the first paint does not wait on client JS.
 */
export default function Home() {
  return (
    <>
      <HomeHero />
      <FindYourFitSection />
      <BlogsSection blogs={HOME_BLOGS} />
      <DontSettleSection />
      <RankingSection />
      <AboutSection />
      <SubjectsSection />
    </>
  );
}
