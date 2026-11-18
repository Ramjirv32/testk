export function notifyAdminToast(message: string): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(new CustomEvent('tru-admin-toast', { detail: { message } }));
}
