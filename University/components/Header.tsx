'use client';

import Link from 'next/link';
import { useAuth } from '@/contexts/AuthContext';
import CurrencySelector from '@/components/CurrencySelector';

export default function Header() {
  const { user, logout } = useAuth();

  const handleLogout = () => {
    void logout();
  };

  return (
    <section className="section1" style={{ padding: '0px 0px 0px 0px' }}>
      <div style={{ display: 'flex', justifyContent: 'end', alignItems: 'center', gap: '20px' }}>
      </div>

      <nav className="navbar navbar-expand-lg navbar-light bg-light">
        <div className="container-fluid mobile_nav_container">
          <Link prefetch={false} className="navbar-brand" href="/">
            <img
              src="/images/trulogo2-opt.webp"
              alt="TRU Logo"
              width={180}
              height={63}
              fetchPriority="high"
            />
          </Link>
          <button
            className="navbar-toggler"
            type="button"
            data-bs-toggle="collapse"
            data-bs-target="#navbarNav"
            aria-controls="navbarNav"
            aria-expanded="false"
            aria-label="Toggle navigation"
          >
            <span className="navbar-toggler-icon"></span>
          </button>
          <div className="collapse navbar-collapse" id="navbarNav">
            <ul className="navbar-nav">
              <li className="nav-item dropdown">
                <a
                  className="nav-link dropdown-toggle"
                  href="#"
                  id="navbarDropdown1"
                  role="button"
                  data-bs-toggle="dropdown"
                  aria-expanded="false"
                  style={{ color: 'black' }}
                >
                  TRU AI
                </a>
                <ul className="dropdown-menu" aria-labelledby="navbarDropdown1">
                  <li><Link prefetch={false} className="dropdown-item" href="/ranking">TRU Ranking</Link></li>
                  <li><Link prefetch={false} className="dropdown-item" href="/">TRU Connect</Link></li>
                  <li><Link prefetch={false} className="dropdown-item" href="/tru-ai">TRU AI</Link></li>
                </ul>
              </li>

              <li className="nav-item dropdown">
                <a
                  className="nav-link dropdown-toggle"
                  href="#"
                  id="navbarDropdown2"
                  role="button"
                  data-bs-toggle="dropdown"
                  aria-expanded="false"
                >
                  TRU Education
                </a>
                <ul className="dropdown-menu" aria-labelledby="navbarDropdown2">
                  <li><Link prefetch={false} className="dropdown-item" href="/school_solution">School Solutions</Link></li>
                  <li><Link prefetch={false} className="dropdown-item" href="/academic_institution">Academic Institutions</Link></li>
                </ul>
              </li>

              <li className="nav-item dropdown">
                <a
                  className="nav-link dropdown-toggle"
                  href="#"
                  id="navbarDropdown3"
                  role="button"
                  data-bs-toggle="dropdown"
                  aria-expanded="false"
                >
                  About TRU
                </a>
                <ul className="dropdown-menu" aria-labelledby="navbarDropdown3">
                  <li><Link prefetch={false} className="dropdown-item" href="/our_story">Our Story</Link></li>
                  <li><Link prefetch={false} className="dropdown-item" href="/core_team">Core Team</Link></li>
                </ul>
              </li>

              <li className="nav-item">
                <Link prefetch={false} className="nav-link" href="/filter_university">TRU Overseas</Link>
              </li>
              <li className="nav-item">
                <Link prefetch={false} className="nav-link" href="/all-blogs">TRU Blog</Link>
              </li>
              <li className="nav-item">
                <a className="nav-link" href="https://learning.toprankinguniversity.com">TRU Learning</a>
              </li>
            </ul>
          </div>

          <CurrencySelector />

          {user ? (
            <div className="dropdown login_button ml-3" id="login-button">
              <button
                className="btn dropdown-toggle"
                type="button"
                data-bs-toggle="dropdown"
                aria-expanded="false"
              >
                <img src="/images/login-white-opt.png" alt="Login" className="ml-3" />
              </button>
              <ul
                className="dropdown-menu"
                style={{
                  minWidth: '200px',
                  right: 0,
                  left: 'auto',
                  zIndex: 1050,
                  backgroundColor: '#fff',
                  border: '1px solid rgba(0,0,0,.15)',
                  borderRadius: '0.25rem',
                  boxShadow: '0 0.5rem 1rem rgba(0,0,0,.175)',
                }}
              >
                {user.role === 'admin' ? (
                  <li>
                    <Link
                      className="dropdown-item"
                      href="/admin"
                      style={{ padding: '0.5rem 1rem', color: '#212529', whiteSpace: 'nowrap' }}
                    >
                      <i className="fas fa-user-shield me-2"></i>
                      Admin Dashboard
                    </Link>
                  </li>
                ) : (
                  <li>
                    <Link
                      className="dropdown-item"
                      href="/student"
                      style={{ padding: '0.5rem 1rem', color: '#212529', whiteSpace: 'nowrap' }}
                    >
                      <i className="fas fa-user me-2"></i>
                      Student Dashboard
                    </Link>
                  </li>
                )}
                <li><hr className="dropdown-divider" /></li>
                <li>
                  <a
                    className="dropdown-item"
                    id="logout"
                    style={{
                      cursor: 'pointer',
                      padding: '0.5rem 1rem',
                      color: '#dc3545',
                      whiteSpace: 'nowrap',
                    }}
                    onClick={handleLogout}
                  >
                    <i className="fas fa-sign-out-alt me-2"></i>
                    Logout
                  </a>
                </li>
              </ul>
            </div>
          ) : (
            <div className="d-flex align-items-center justify-content-end" style={{ marginLeft: '10px' }}>
              <div className="mobile_login">
                <Link prefetch href="/login">
                  <img src="/images/login-white-opt.png" alt="Login" className="ml-3" />
                </Link>
              </div>
              <div className="login_button">
                <button className="btn">
                  <Link prefetch href="/login">Login</Link>
                </button>
                <button className="btn signup-btn">
                  <Link prefetch href="/signup">Signup</Link>
                </button>
              </div>
            </div>
          )}
        </div>
      </nav>
    </section>
  );
}
