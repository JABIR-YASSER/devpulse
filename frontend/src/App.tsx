import { useEffect, useState } from 'react';

type BackendStatus = 'checking' | 'online' | 'offline';

const statusLabels: Record<BackendStatus, string> = {
  checking: 'Checking API',
  online: 'API connected',
  offline: 'API unavailable',
};

function App() {
  const [backendStatus, setBackendStatus] = useState<BackendStatus>('checking');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();

    fetch('/api/v1/health', { signal: controller.signal })
      .then((response) => {
        if (!response.ok) {
          throw new Error('Health request failed');
        }
        return response.json() as Promise<{ status: string }>;
      })
      .then((health) => {
        setBackendStatus(health.status === 'ok' ? 'online' : 'offline');
      })
      .catch((error: unknown) => {
        if (error instanceof Error && error.name === 'AbortError') {
          return;
        }
        setBackendStatus('offline');
      });

    return () => controller.abort();
  }, [attempt]);

  const retryHealthCheck = () => {
    setBackendStatus('checking');
    setAttempt((current) => current + 1);
  };

  return (
    <div className="app-shell">
      <header className="topbar">
        <a className="brand" href="/" aria-label="DevPulse home">
          <span className="brand-mark" aria-hidden="true">
            D
          </span>
          <span>DevPulse</span>
        </a>
        <span className="topbar-label">LOCAL SYSTEM HEALTH</span>
      </header>

      <main className="content">
        <section className="hero" aria-labelledby="page-title">
          <div className="eyebrow">
            <span className="eyebrow-dot" />
            PROJECT FOUNDATION
          </div>
          <h1 id="page-title">
            A clearer view
            <br />
            of your system.
          </h1>
          <p className="hero-copy">
            DevPulse is being built as a lightweight, local-first home for system performance
            insights. This foundation connects the interface to its local backend.
          </p>
          <div className="connection-row">
            <span className={'status-indicator status-' + backendStatus} aria-hidden="true" />
            <span className="connection-label" aria-live="polite">
              {statusLabels[backendStatus]}
            </span>
            {backendStatus === 'offline' && (
              <button className="retry-button" type="button" onClick={retryHealthCheck}>
                Retry
              </button>
            )}
          </div>
        </section>

        <section className="foundation-grid" aria-label="Foundation status">
          <article className="foundation-card">
            <span className="card-index">01</span>
            <div>
              <h2>Local API</h2>
              <p>Health route is ready at the local service boundary.</p>
            </div>
            <span className="card-state">READY</span>
          </article>
          <article className="foundation-card">
            <span className="card-index">02</span>
            <div>
              <h2>System collectors</h2>
              <p>Provider interfaces are planned for the next milestone.</p>
            </div>
            <span className="card-state card-state-pending">NEXT</span>
          </article>
          <article className="foundation-card">
            <span className="card-index">03</span>
            <div>
              <h2>History and alerts</h2>
              <p>SQLite storage and threshold rules are planned work.</p>
            </div>
            <span className="card-state card-state-pending">PLANNED</span>
          </article>
        </section>

        <footer className="page-footer">
          <span>Built to stay local.</span>
          <span>No sample readings are displayed.</span>
        </footer>
      </main>
    </div>
  );
}

export default App;
