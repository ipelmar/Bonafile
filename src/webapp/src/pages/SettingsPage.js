import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { localAPI } from '../utils/localAPI';

export default function SettingsPage() {
  const [enabled, setEnabled] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [saved, setSaved] = useState(false);
  useEffect(() => {
    let active = true;
    localAPI('local_settings', {}).then(data => {
      if (active) setEnabled(data.settings.recoverInterruptedUpdates);
    }).catch(error => { if (active) setError(error.message); });
    return () => { active = false; };
  }, []);
  async function changeRecovery(event) {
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
  return <div className='background help-background'><main className='help-shell'>
    <header className='help-topbar'><Link to='/'>Home</Link><h1>Settings</h1><Link to='/help#update-recovery'>Help</Link></header>
    <section className='help-card'>
      <h2>Local update recovery</h2>
      <p>This preference applies to checkouts managed by this local Bonafile instance. It does not change shared patches, history, or other users’ settings.</p>
      <label><input type='checkbox' checked={enabled === true} disabled={enabled === null || busy} onChange={changeRecovery} /> Recover interrupted updates</label>
      <p>Off by default for faster updates. Turning this on protects direct text updates against interruptions by saving recovery information to disk. Durable writes can noticeably reduce performance.</p>
      <p>Recovery currently covers direct text updates. Branch switches and staged file replacements are not covered. Existing recovery journals are processed when their project reopens, even after this option is turned off.</p>
      {enabled === null && !error && <p role='status'>Loading settings…</p>}
      {busy && <p role='status'>Saving…</p>}
      {saved && <p role='status'>Setting saved.</p>}
      {error && <p role='alert'>{error}</p>}
    </section>
  </main></div>;
}
