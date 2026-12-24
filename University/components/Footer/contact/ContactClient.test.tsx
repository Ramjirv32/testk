import { describe, it, expect, vi, afterEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import ContactClient from './ContactClient';

// Regression test: the form must actually submit to the backend — the old
// implementation faked success with a setTimeout and never sent anything.
describe('ContactClient', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('POSTs the form data to the contact endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ message: 'Thanks — your message has been sent.' }), {
        status: 201,
        headers: { 'Content-Type': 'application/json' },
      })
    );
    vi.stubGlobal('fetch', fetchMock);

    render(<ContactClient />);
    fireEvent.change(screen.getByLabelText(/name:/i), { target: { value: 'Test User' } });
    fireEvent.change(screen.getByLabelText(/phone no:/i), { target: { value: '9876543210' } });
    fireEvent.change(screen.getByLabelText(/email address:/i), { target: { value: 'test@example.com' } });
    fireEvent.change(screen.getByLabelText(/message:/i), { target: { value: 'Hello there' } });
    fireEvent.click(screen.getByRole('button', { name: /submit/i }));

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    const [url, init] = fetchMock.mock.calls[0];
    expect(String(url)).toContain('/api/public/contact');
    const payload = JSON.parse(String(init?.body));
    expect(payload).toMatchObject({
      name: 'Test User',
      email: 'test@example.com',
      message: 'Hello there',
    });
  });

  it('shows the server success message only after a real 2xx', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ message: 'Thanks — your message has been sent. Our team will get back to you shortly.' }), {
        status: 201,
        headers: { 'Content-Type': 'application/json' },
      })
    ));
    render(<ContactClient />);
    fireEvent.change(screen.getByLabelText(/name:/i), { target: { value: 'Test User' } });
    fireEvent.change(screen.getByLabelText(/phone no:/i), { target: { value: '9876543210' } });
    fireEvent.change(screen.getByLabelText(/email address:/i), { target: { value: 'test@example.com' } });
    fireEvent.change(screen.getByLabelText(/message:/i), { target: { value: 'Hello there' } });
    fireEvent.click(screen.getByRole('button', { name: /submit/i }));

    expect(await screen.findByRole('status')).toHaveTextContent(/message has been sent/i);
  });

  it('shows the backend error and never claims success on failure', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: 'Please enter a valid email address.', code: 'validation_failed' }), {
        status: 400,
        headers: { 'Content-Type': 'application/json' },
      })
    ));
    render(<ContactClient />);
    fireEvent.change(screen.getByLabelText(/name:/i), { target: { value: 'Test User' } });
    fireEvent.change(screen.getByLabelText(/phone no:/i), { target: { value: '9876543210' } });
    fireEvent.change(screen.getByLabelText(/email address:/i), { target: { value: 'test@example.com' } });
    fireEvent.change(screen.getByLabelText(/message:/i), { target: { value: 'Hello there' } });
    fireEvent.click(screen.getByRole('button', { name: /submit/i }));

    expect(await screen.findByRole('alert')).toHaveTextContent(/valid email/i);
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });
});
