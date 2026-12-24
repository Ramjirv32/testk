import Image from 'next/image';

// Full-page loader used everywhere the app is still loading a screen.
// White background with the spinning TRU logo, matching the login redirect.
export default function LoadingScreen({ label = 'Loading…' }: { label?: string }) {
  return (
    <div
      role="status"
      aria-live="polite"
      style={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        backgroundColor: '#fff',
      }}
    >
      <span className="visually-hidden">{label}</span>
      <style
        dangerouslySetInnerHTML={{
          __html: `
          @keyframes tru-loader-spin {
            0% { transform: rotate(0deg); }
            100% { transform: rotate(360deg); }
          }
          .tru-loader-ring {
            position: absolute;
            width: 200px;
            height: 200px;
            border: 8px solid #f3f3f3;
            border-top: 8px solid #070642;
            border-radius: 50%;
            animation: tru-loader-spin 1s linear infinite;
          }
        `,
        }}
      />
      <div
        style={{
          position: 'relative',
          width: '200px',
          height: '200px',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        <div className="tru-loader-ring" />
        <Image
          src="/images/tru-icon.png"
          alt=""
          width={100}
          height={100}
          priority
          style={{
            position: 'absolute',
            top: '50%',
            left: '50%',
            transform: 'translate(-50%, -50%)',
            maxWidth: '100px',
            zIndex: 1,
          }}
        />
      </div>
    </div>
  );
}
