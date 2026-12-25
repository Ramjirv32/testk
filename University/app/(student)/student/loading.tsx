export default function StudentAreaLoading() {
    return (
        <div
            style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                minHeight: '60vh',
                color: '#070642',
                fontSize: 14,
                fontWeight: 600,
                gap: 10,
            }}
            role="status"
            aria-live="polite"
        >
            <span
                aria-hidden="true"
                style={{
                    width: 16,
                    height: 16,
                    borderRadius: '50%',
                    border: '2px solid #e5dcd0',
                    borderTopColor: '#9a3197',
                    display: 'inline-block',
                    animation: 'truStudentSpin 0.7s linear infinite',
                }}
            />
            Loading…
            <style>{`@keyframes truStudentSpin { to { transform: rotate(360deg); } }`}</style>
        </div>
    );
}
