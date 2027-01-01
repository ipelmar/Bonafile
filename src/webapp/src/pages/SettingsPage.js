import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import PixelIcon from '../components/PixelIcon';
import { localAPI } from '../utils/localAPI';
import './SettingsPage.css';

export default function SettingsPage() {
  const [enabled, setEnabled] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [saved, setSaved] = useState(false);
  const [loadAttempt, setLoadAttempt] = useState(0);

  useEffect(() => {
    let active = true;
    setError('');
    localAPI('local_settings', {}).then(data => {
      if (active) setEnabled(data.settings.recoverInterruptedUpdates);
    }).catch(error => { if (active) setError(error.message); });
    return () => { active = false; };
  }, [loadAttempt]);

  async function changeRecovery(event) {
    if (busy || enabled === null) return;
    const next = event.target.checked;
    setBusy(true);
    setError('');
    setSaved(false);
    try {
      const data = await localAPI('local_settings', { recoverInterruptedUpdates: next });
      setEnabled(data.settings.recoverInterruptedUpdates);
      setSaved(true);
    } catch (error) { setError(error.message); }
    finally { setBusy(false); }
  }

  return (
    <div className='background settings-background'>
      <main className='settings-shell'>
        <nav className='settings-navigation' aria-label='Settings navigation'>
          <Link className='settings-navigation-link' to='/'><PixelIcon name='previous' size={14} /> Home</Link>
          <Link className='settings-navigation-link' to='/help#update-recovery'>Help <PixelIcon name='next' size={14} /></Link>
        </nav>
        <header className='settings-heading'><h1>Settings</h1></header>
        <section className='settings-card' aria-labelledby='settings-updates-title'>
          <header className='settings-card-heading'>
            <h2 id='settings-updates-title'>Updates</h2>
          </header>
          <label className='settings-row'>
            <span className='settings-icon'><PixelIcon name='sync' size={22} /></span>
            <span className='settings-label'>Recover interrupted updates</span>
            <span className='settings-toggle'>
              <span className='settings-toggle-state' aria-hidden='true'>{enabled === null ? '—' : enabled ? 'On' : 'Off'}</span>
              <input type='checkbox' role='switch' aria-label='Recover interrupted updates'
                checked={enabled === true} disabled={enabled === null || busy} onChange={changeRecovery} />
              <span className='settings-switch-track' aria-hidden='true' />
            </span>
          </label>
        </section>
        <div className='settings-feedback'>
          <span role='status'>{busy ? 'Saving…' : enabled === null && !error ? 'Loading settings…' : saved ? 'Setting saved.' : ''}</span>
          {error && <div className='settings-error'>
            <span role='alert'>{error}</span>
            {enabled === null && <button type='button' onClick={() => setLoadAttempt(value => value + 1)}>Retry</button>}
          </div>}
        </div>
      </main>
    </div>
  );
}
