export default function Loading() {
  return (
    <div style={{
      minHeight: '80vh',
      display: 'flex',
      flexDirection: 'column',
      alignItems: 'center',
      justifyContent: 'center',
      gap: '16px',
      fontFamily: 'system-ui, sans-serif'
    }}>
      <div style={{
        width: '48px',
        height: '48px',
        borderRadius: '50%',
        border: '4px solid #e2e8f0',
        borderTopColor: '#4834d4',
        animation: 'collegeSpin 1s linear infinite'
      }} />
      <span style={{ fontSize: '15px', color: '#64748b', fontWeight: 600 }}>
        Loading institution profile...
      </span>
      <style>{`
        @keyframes collegeSpin { 0% { transform: rotate(0deg); } 100% { transform: rotate(360deg); } }
      `}</style>
    </div>
  );
}
