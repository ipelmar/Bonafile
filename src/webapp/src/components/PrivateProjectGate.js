import React, { createContext, useContext, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { motion } from 'framer-motion';
import { EntranceBox, PixelButton, pixelMotion } from './PixelUI';
import PixelIcon from './PixelIcon';
import HelpButton from './HelpButton';
import HomeSvg from '../assets/home.svg';
import { localAPI } from '../utils/localAPI';
import { forgetPrivateProject, hasPrivateLabel, isPrivateProject, isUnlocked, rememberPrivateLabel, rememberPrivateProject } from '../utils/privateProjects';

const LockProjectContext = createContext(null);

export function PrivateProjectLock() {
  const lock = useContext(LockProjectContext);
  return lock && (
    <motion.button type='button' className='projectHeader changesButton'
      aria-label='Lock project' onClick={lock}
      whileTap={{ scale: 0.97 }} whileHover={{ y: -2 }} transition={pixelMotion}>
      <h1>Lock</h1>
    </motion.button>
  );
}

export default function PrivateProjectGate({ children }) {
  const { projectName } = useParams();
  return isPrivateProject(projectName)
    ? <PrivateProject key={projectName} name={projectName}>{children}</PrivateProject>
    : children;
}

function PrivateProject({ name, children }) {
  const [access, setAccess] = useState(() => {
    if (!isUnlocked(name)) return 'locked';
    return hasPrivateLabel(name) ? 'unlocked' : 'loading-label';
  });
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    if (access !== 'loading-label') return;
    let active = true;
    localAPI('private_label', { name }).then(({ label }) => {
      if (active) rememberPrivateLabel(name, label);
    }).catch(() => {
      // The encrypted label can be temporarily unavailable while the key is still valid.
    }).finally(() => {
      if (active) setAccess(isUnlocked(name) ? 'unlocked' : 'locked');
    });
    return () => { active = false; };
  }, [access, name]);

  async function unlock(event) {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      const { key, label } = await localAPI('unlock_project', { name, password });
      rememberPrivateProject(name, key, label);
      setPassword('');
      setAccess('unlocked');
    } catch (error) {
      setError(error.message);
    } finally {
      setBusy(false);
    }
  }

  if (access === 'unlocked') return (
    <LockProjectContext.Provider value={() => {
      forgetPrivateProject(name);
      setPassword('');
      setError('');
      setAccess('locked');
    }}>
      {children}
    </LockProjectContext.Provider>
  );
  return (
    <div className='background create-project-background'>
      <main className='create-project-shell private-project-shell'>
        <header className='create-project-header'>
          <Link to='/' className='create-home-button' aria-label='Home'>
            <img className='HomeButton' src={HomeSvg} alt='' />
          </Link>
          <div><PixelIcon name='project' size={23} /><strong>Bonafile</strong></div>
          <HelpButton />
        </header>
        <EntranceBox className='box-new-project private-project-panel' aria-labelledby='private-project-heading'>
          <header className='private-project-heading'>
            <span className='private-project-icon'><PixelIcon name='lock' size={23} /></span>
            <div>
              <h1 id='private-project-heading'>Private project</h1>
              {access === 'locked' && <p>Enter the project password to view its files and history.</p>}
            </div>
          </header>
          {access === 'loading-label' ? (
            <p role='status'>Opening project…</p>
          ) : <form className='pixel-dialog-form' onSubmit={unlock}>
            <label><span>Project password</span>
              <input className='newProjectInput' type='password' autoFocus autoComplete='current-password' maxLength={1024}
                aria-invalid={error ? true : undefined} aria-describedby={error ? 'private-project-error' : undefined}
                value={password} onChange={event => setPassword(event.target.value)} required />
            </label>
            {error && <p id='private-project-error' role='alert' className='private-project-error'>{error}</p>}
            <footer className='create-folder-actions'>
              <PixelButton primary type='submit' disabled={busy || !password}>
                {busy ? <span className='project-head-spinner' aria-hidden='true' /> : <PixelIcon name='lock' size={16} />}
                {busy ? 'Unlocking…' : 'Unlock project'}
              </PixelButton>
            </footer>
          </form>}
          <details className='private-project-id'>
            <summary>Project ID</summary>
            <code>{name}</code>
          </details>
        </EntranceBox>
      </main>
    </div>
  );
}
