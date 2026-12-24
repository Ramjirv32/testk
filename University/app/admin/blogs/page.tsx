'use client';

import { useCallback, useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface Category { id: string; name: string; slug: string; status: string; }
interface Blog {
    id: string; title: string; slug: string; description: string; content: string;
    image?: string; category_id?: string; date?: string; status: string;
    author?: string; meta_title?: string; meta_description?: string; meta_keywords?: string; canonical_url?: string;
}

const emptyBlog = {
    title: '', slug: '', description: '', content: '', image: '', category_id: '', date: '', status: 'active',
    author: '', meta_title: '', meta_description: '', meta_keywords: '', canonical_url: '',
};

export default function AdminBlogsPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const [tab, setTab] = useState<'blogs' | 'categories'>('blogs');
    const [blogs, setBlogs] = useState<Blog[]>([]);
    const [search, setSearch] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const pageSize = 20;
    const [categories, setCategories] = useState<Category[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [blogError, setBlogError] = useState('');
    const [categoryError, setCategoryError] = useState('');
    const [toast, setToast] = useState('');
    const [modal, setModal] = useState<null | 'blog' | 'category'>(null);
    const [editing, setEditing] = useState<string | null>(null);
    const [blogForm, setBlogForm] = useState(emptyBlog);
    const [catForm, setCatForm] = useState({ name: '', slug: '', status: 'active' });
    const [saving, setSaving] = useState(false);
    const [uploading, setUploading] = useState(false);
    // One row action at a time: a second click must not fire a duplicate
    // publish/delete while the first request is still in flight.
    const [busyId, setBusyId] = useState<string | null>(null);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        setBlogError('');
        setCategoryError('');
        try {
            const [b, c] = await Promise.all([
                fetch(`${API_URL}/api/admin/blogs?${new URLSearchParams({
                    ...(search.trim() ? { q: search.trim() } : {}),
                    page: String(page),
                    limit: String(pageSize),
                }).toString()}`, { credentials: 'include' }),
                fetch(`${API_URL}/api/admin/blog-categories`, { credentials: 'include' }),
            ]);
            if (b.ok) {
                const d = await b.json();
                setBlogs(Array.isArray(d?.blogs) ? d.blogs : []);
                setTotal(Number(d?.total) || 0);
                setTotalPages(Math.max(1, Number(d?.totalPages) || 1));
            }
            else { const bd = await b.json().catch(() => null); setBlogError((bd && bd.error) || safeApiErrorMessage(b.status)); }
            if (c.ok) { const d = await c.json(); setCategories(Array.isArray(d?.categories) ? d.categories : []); }
            else { const cd = await c.json().catch(() => null); setCategoryError((cd && cd.error) || safeApiErrorMessage(c.status)); }
            if (!b.ok && !c.ok) setError('Could not load blog data.')
        } catch { setError('Could not load blog data.'); }
        finally { setLoading(false); }
    }, [search, page]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);
    useEffect(() => { setPage(1); }, [search]);
    useEffect(() => { if (!toast) return; const t = setTimeout(() => setToast(''), 3000); return () => clearTimeout(t); }, [toast]);

    const openBlog = (row?: Blog) => {
        setEditing(row?.id || null);
        setBlogForm(row ? {
            title: row.title, slug: row.slug, description: row.description, content: row.content,
            image: row.image || '', category_id: row.category_id || '', date: row.date || '', status: row.status || 'active',
            author: row.author || '', meta_title: row.meta_title || '', meta_description: row.meta_description || '',
            meta_keywords: row.meta_keywords || '', canonical_url: row.canonical_url || '',
        } : emptyBlog);
        setModal('blog');
    };

    const saveBlog = async (e: React.FormEvent) => {
        e.preventDefault();
        setSaving(true);
        try {
            const res = await fetch(editing ? `${API_URL}/api/admin/blogs/${editing}` : `${API_URL}/api/admin/blogs`, {
                method: editing ? 'PUT' : 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(blogForm),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setToast(body?.error || safeApiErrorMessage(res.status)); return; }
            setModal(null);
            setToast(editing ? 'Blog updated.' : 'Blog created.');
            await load();
        } catch { setToast('Could not save the blog.'); }
        finally { setSaving(false); }
    };

    const togglePublish = async (row: Blog) => {
        if (busyId) return;
        const next = row.status === 'active' ? 'inactive' : 'active';
        setBusyId(row.id);
        try {
            const res = await fetch(`${API_URL}/api/admin/blogs/${row.id}`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    title: row.title, slug: row.slug, description: row.description, content: row.content,
                    image: row.image || '', category_id: row.category_id || '', date: row.date || '', status: next,
                    author: row.author || '', meta_title: row.meta_title || '', meta_description: row.meta_description || '',
                    meta_keywords: row.meta_keywords || '', canonical_url: row.canonical_url || '',
                }),
            });
            const body = await res.json().catch(() => null);
            setToast(res.ok ? (next === 'active' ? 'Blog published.' : 'Blog unpublished.') : (body?.error || safeApiErrorMessage(res.status)));
            if (res.ok) await load();
        } catch {
            setToast('Could not update the blog.');
        } finally {
            setBusyId(null);
        }
    };

    const removeBlog = async (row: Blog) => {
        if (busyId) return;
        if (!confirm(`Delete “${row.title}”?`)) return;
        setBusyId(row.id);
        try {
            const res = await fetch(`${API_URL}/api/admin/blogs/${row.id}`, { method: 'DELETE', credentials: 'include' });
            const body = await res.json().catch(() => null);
            setToast(res.ok ? 'Blog deleted.' : (body?.error || safeApiErrorMessage(res.status)));
            if (res.ok) await load();
        } catch {
            setToast('Could not reach the service. Please check your connection and try again.');
        } finally {
            setBusyId(null);
        }
    };

    const saveCategory = async (e: React.FormEvent) => {
        e.preventDefault();
        setSaving(true);
        try {
            const res = await fetch(editing ? `${API_URL}/api/admin/blog-categories/${editing}` : `${API_URL}/api/admin/blog-categories`, {
                method: editing ? 'PUT' : 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(catForm),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setToast(body?.error || safeApiErrorMessage(res.status)); return; }
            setModal(null);
            setToast(editing ? 'Category updated.' : 'Category created.');
            await load();
        } catch { setToast('Could not save the category.'); }
        finally { setSaving(false); }
    };

    const removeCategory = async (row: Category) => {
        if (busyId) return;
        if (!confirm(`Delete category “${row.name}”?`)) return;
        setBusyId(row.id);
        try {
            const res = await fetch(`${API_URL}/api/admin/blog-categories/${row.id}`, { method: 'DELETE', credentials: 'include' });
            const body = await res.json().catch(() => null);
            setToast(res.ok ? 'Category deleted.' : (body?.error || safeApiErrorMessage(res.status)));
            if (res.ok) await load();
        } catch {
            setToast('Could not reach the service. Please check your connection and try again.');
        } finally {
            setBusyId(null);
        }
    };

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-blog me-2" /> Blog
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>Write posts and manage categories</p>
                    </div>
                    <button className="btn btn-primary px-4" onClick={() => {
                        setEditing(null);
                        if (tab === 'blogs') openBlog();
                        else { setCatForm({ name: '', slug: '', status: 'active' }); setModal('category'); }
                    }}>
                        <i className="fas fa-plus me-2" /> Add {tab === 'blogs' ? 'Blog' : 'Category'}
                    </button>
                </div>

                <ul className="nav nav-tabs mb-3 flex-nowrap" style={{ overflowX: 'auto' }}>
                    <li className="nav-item"><button className={`nav-link${tab === 'blogs' ? ' active' : ''}`} onClick={() => setTab('blogs')}>Blogs ({blogs.length})</button></li>
                    <li className="nav-item"><button className={`nav-link${tab === 'categories' ? ' active' : ''}`} onClick={() => setTab('categories')}>Categories ({categories.length})</button></li>
                </ul>

                {toast && <div className="alert alert-info py-2">{toast}</div>}
                {error && <div className="alert alert-danger">{error}</div>}

                <div className="card border-0 shadow-sm">
                    {tab === 'blogs' && (
                        <div className="p-2 border-bottom">
                            <input
                                className="form-control form-control-sm"
                                style={{ maxWidth: 280 }}
                                placeholder="Search blog title or slug…"
                                value={search}
                                onChange={(e) => setSearch(e.target.value)}
                            />
                        </div>
                    )}
                    <div className="table-responsive">
                        {tab === 'blogs' ? (
                            <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                                <thead style={{ backgroundColor: '#f9fafb' }}>
                                    <tr><th style={{ padding: '12px 14px' }}>Title</th><th style={{ padding: '12px 14px' }}>Category</th><th style={{ padding: '12px 14px' }}>Date</th><th style={{ padding: '12px 14px' }}>Status</th><th style={{ padding: '12px 14px', textAlign: 'center' }}>Actions</th></tr>
                                </thead>
                                <tbody>
                                    {loading ? <tr><td colSpan={5} className="text-center py-4 text-muted">Loading…</td></tr>
                                        : blogs.length === 0 ? <tr><td colSpan={5} className="text-center py-4 text-muted">No blogs yet.</td></tr>
                                        : blogs.map((row) => (
                                            <tr key={row.id}>
                                                <td style={{ padding: '10px 14px' }}><div style={{ fontWeight: 600 }}>{row.title}</div><div className="text-muted" style={{ fontSize: 11 }}>{row.slug}</div></td>
                                                <td style={{ padding: '10px 14px' }}>{categories.find((c) => c.id === row.category_id)?.name || '—'}</td>
                                                <td style={{ padding: '10px 14px' }}>{row.date || '—'}</td>
                                                <td style={{ padding: '10px 14px' }}><span className={`badge ${row.status === 'inactive' ? 'bg-secondary' : 'bg-success'}`}>{row.status}</span></td>
                                                <td style={{ padding: '10px 14px', textAlign: 'center', whiteSpace: 'nowrap' }}>
                                                    <button className="btn btn-sm btn-link p-1" onClick={() => openBlog(row)}>Edit</button>
                                                    <a className="btn btn-sm btn-link p-1" href={`/blog/${encodeURIComponent(row.slug)}`} target="_blank" rel="noreferrer">Preview</a>
                                                    <button className="btn btn-sm btn-link p-1" disabled={busyId === row.id} onClick={() => void togglePublish(row)}>
                                                        {busyId === row.id ? 'Working…' : row.status === 'active' ? 'Unpublish' : 'Publish'}
                                                    </button>
                                                    <button className="btn btn-sm btn-link p-1 text-danger" disabled={busyId === row.id} onClick={() => void removeBlog(row)}>Delete</button>
                                                </td>
                                            </tr>
                                        ))}
                                </tbody>
                            </table>
                        ) : (
                            <>
                            {categoryError && (
                                <div role="alert" className="alert alert-danger py-2 d-flex align-items-center justify-content-between" style={{ fontSize: 13 }}>
                                    <span>{categoryError}</span>
                                    <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void load()}>Retry</button>
                                </div>
                            )}
                            <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                                <thead style={{ backgroundColor: '#f9fafb' }}>
                                    <tr><th style={{ padding: '12px 14px' }}>Name</th><th style={{ padding: '12px 14px' }}>Slug</th><th style={{ padding: '12px 14px' }}>Status</th><th style={{ padding: '12px 14px', textAlign: 'center' }}>Actions</th></tr>
                                </thead>
                                <tbody>
                                    {loading ? <tr><td colSpan={4} className="text-center py-4 text-muted">Loading…</td></tr>
                                        : categories.map((row) => (
                                            <tr key={row.id}>
                                                <td style={{ padding: '10px 14px' }}>{row.name}</td>
                                                <td style={{ padding: '10px 14px' }}>{row.slug}</td>
                                                <td style={{ padding: '10px 14px' }}><span className={`badge ${row.status === 'inactive' ? 'bg-secondary' : 'bg-success'}`}>{row.status}</span></td>
                                                <td style={{ padding: '10px 14px', textAlign: 'center', whiteSpace: 'nowrap' }}>
                                                    <button className="btn btn-sm btn-link p-1" onClick={() => { setEditing(row.id); setCatForm({ name: row.name, slug: row.slug, status: row.status }); setModal('category'); }}>Edit</button>
                                                    <button className="btn btn-sm btn-link p-1 text-danger" disabled={busyId === row.id} onClick={() => void removeCategory(row)}>Delete</button>
                                                </td>
                                            </tr>
                                        ))}
                                </tbody>
                            </table>
                            </>
                        )}
                    </div>
                    {tab === 'blogs' && (
                        <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="blogs" />
                    )}
                </div>
            </div>

            {modal && (
                <div style={{ position: 'fixed', inset: 0, zIndex: 2000, backgroundColor: 'rgba(7,6,66,0.45)', display: 'flex', alignItems: 'flex-start', justifyContent: 'center', padding: '40px 16px', overflowY: 'auto' }} onClick={() => (saving ? null : setModal(null))}>
                    <div className="card border-0 shadow-lg" style={{ width: '100%', maxWidth: modal === 'blog' ? 780 : 520, borderRadius: 10 }} onClick={(e) => e.stopPropagation()}>
                        <div className="card-header d-flex justify-content-between align-items-center" style={{ backgroundColor: '#070642', color: '#fff' }}>
                            <h5 className="mb-0" style={{ fontSize: 16 }}>{editing ? 'Edit' : 'Add'} {modal === 'blog' ? 'Blog' : 'Category'}</h5>
                            <button className="btn-close btn-close-white" onClick={() => setModal(null)} />
                        </div>
                        {modal === 'blog' ? (
                            <form onSubmit={saveBlog}>
                                <div className="card-body" style={{ height: 'auto', overflow: 'visible' }}>
                                    <div className="row g-3">
                                        <div className="col-md-8"><label className="form-label">Title</label><input className="form-control" required value={blogForm.title} onChange={(e) => setBlogForm({ ...blogForm, title: e.target.value })} /></div>
                                        <div className="col-md-4"><label className="form-label">Slug</label><input className="form-control" value={blogForm.slug} onChange={(e) => setBlogForm({ ...blogForm, slug: e.target.value })} placeholder="auto" /></div>
                                        <div className="col-md-6"><label className="form-label">Category</label><select className="form-select" value={blogForm.category_id} onChange={(e) => setBlogForm({ ...blogForm, category_id: e.target.value })}><option value="">Select</option>{categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}</select></div>
                                        <div className="col-md-3"><label className="form-label">Date</label><input type="date" className="form-control" value={blogForm.date} onChange={(e) => setBlogForm({ ...blogForm, date: e.target.value })} /></div>
                                        <div className="col-md-3"><label className="form-label">Status</label><select className="form-select" value={blogForm.status} onChange={(e) => setBlogForm({ ...blogForm, status: e.target.value })}><option value="active">Active</option><option value="inactive">Inactive</option></select></div>
                                        <div className="col-md-4"><label className="form-label">Author</label><input className="form-control" value={blogForm.author} onChange={(e) => setBlogForm({ ...blogForm, author: e.target.value })} placeholder="TRU Editorial Team" /></div>
                                        <div className="col-md-8">
                                            <label className="form-label">Cover image</label>
                                            <div className="d-flex gap-2">
                                                <input className="form-control" value={blogForm.image} onChange={(e) => setBlogForm({ ...blogForm, image: e.target.value })} placeholder="/images/blog-1.jpg or upload →" />
                                                <label className="btn btn-outline-secondary mb-0 text-nowrap">
                                                    {uploading ? 'Uploading…' : 'Upload'}
                                                    <input
                                                        type="file"
                                                        accept="image/jpeg,image/png,image/webp,image/gif"
                                                        hidden
                                                        onChange={async (e) => {
                                                            const file = e.target.files?.[0];
                                                            if (!file) return;
                                                            setUploading(true);
                                                            try {
                                                                const fd = new FormData();
                                                                fd.append('file', file);
                                                                const res = await fetch(`${API_URL}/api/admin/uploads`, { method: 'POST', credentials: 'include', body: fd });
                                                                const body = await res.json().catch(() => null);
                                                                if (!res.ok) { setToast(body?.error || 'Upload failed.'); return; }
                                                                setBlogForm((f) => ({ ...f, image: body.url }));
                                                                setToast('Image uploaded.');
                                                            } catch { setToast('Upload failed.'); }
                                                            finally { setUploading(false); e.target.value = ''; }
                                                        }}
                                                    />
                                                </label>
                                            </div>
                                            {blogForm.image && (
                                                <img src={blogForm.image.startsWith('http') ? blogForm.image : `${API_URL}${blogForm.image}`} alt="Cover preview" style={{ marginTop: 8, maxHeight: 120, borderRadius: 6 }} />
                                            )}
                                        </div>
                                        <div className="col-12"><hr className="my-1" /><div className="fw-semibold" style={{ fontSize: 13 }}>SEO</div></div>
                                        <div className="col-md-6"><label className="form-label">Meta title</label><input className="form-control" value={blogForm.meta_title} onChange={(e) => setBlogForm({ ...blogForm, meta_title: e.target.value })} placeholder="Defaults to the title" /></div>
                                        <div className="col-md-6"><label className="form-label">Canonical URL</label><input className="form-control" value={blogForm.canonical_url} onChange={(e) => setBlogForm({ ...blogForm, canonical_url: e.target.value })} placeholder="https://…" /></div>
                                        <div className="col-12"><label className="form-label">Meta description</label><textarea className="form-control" rows={2} maxLength={320} value={blogForm.meta_description} onChange={(e) => setBlogForm({ ...blogForm, meta_description: e.target.value })} placeholder="155–160 characters is ideal" /></div>
                                        <div className="col-12"><label className="form-label">Meta keywords</label><input className="form-control" value={blogForm.meta_keywords} onChange={(e) => setBlogForm({ ...blogForm, meta_keywords: e.target.value })} placeholder="study abroad, mbbs, usa" /></div>
                                        <div className="col-12"><label className="form-label">Short Description</label><textarea className="form-control" rows={2} value={blogForm.description} onChange={(e) => setBlogForm({ ...blogForm, description: e.target.value })} /></div>
                                        <div className="col-12"><label className="form-label">Content (HTML allowed)</label><textarea className="form-control" rows={10} value={blogForm.content} onChange={(e) => setBlogForm({ ...blogForm, content: e.target.value })} /></div>
                                    </div>
                                </div>
                                <div className="card-body border-top d-flex justify-content-end gap-2 pt-3"><button type="button" className="btn btn-danger px-4" onClick={() => setModal(null)}>Cancel</button><button type="submit" className="btn btn-primary px-4" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button></div>
                            </form>
                        ) : (
                            <form onSubmit={saveCategory}>
                                <div className="card-body" style={{ height: 'auto', overflow: 'visible' }}>
                                    <div className="mb-3"><label className="form-label">Name</label><input className="form-control" required value={catForm.name} onChange={(e) => setCatForm({ ...catForm, name: e.target.value })} /></div>
                                    <div className="mb-3"><label className="form-label">Slug</label><input className="form-control" value={catForm.slug} onChange={(e) => setCatForm({ ...catForm, slug: e.target.value })} placeholder="auto" /></div>
                                    <div><label className="form-label">Status</label><select className="form-select" value={catForm.status} onChange={(e) => setCatForm({ ...catForm, status: e.target.value })}><option value="active">Active</option><option value="inactive">Inactive</option></select></div>
                                </div>
                                <div className="card-body border-top d-flex justify-content-end gap-2 pt-3"><button type="button" className="btn btn-danger px-4" onClick={() => setModal(null)}>Cancel</button><button type="submit" className="btn btn-primary px-4" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button></div>
                            </form>
                        )}
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
