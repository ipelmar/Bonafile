import React, { createContext, useContext, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { motion } from 'framer-motion';
import { PixelButton, pixelMotion, PixelPanel } from './PixelUI';
import { localAPI } from '../utils/localAPI';
import { forgetPrivateProject, isPrivateProject, isUnlocked, rememberPrivateLabel, rememberPrivateProject } from '../utils/privateProjects';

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
  const [ready, setReady] = useState(false);
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    if (!isUnlocked(name)) return;
    let active = true;
    setBusy(true);
    localAPI('private_label', { name }).then(({ label }) => {
      if (!active) return;
      rememberPrivateLabel(name, label);
      setReady(true);
    }).catch(() => {}).finally(() => { if (active) setBusy(false); });
    return () => { active = false; };
  }, [name]);

  async function unlock(event) {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      const { key, label } = await localAPI('unlock_project', { name, password });
      rememberPrivateProject(name, key, label);
      setPassword('');
      setReady(true);
    } catch (error) {
      setError(error.message);
    } finally {
      setBusy(false);
    }
  }

  if (ready) return (
    <LockProjectContext.Provider value={() => {
      forgetPrivateProject(name);
      setPassword('');
      setError('');
      setReady(false);
    }}>
      {children}
    </LockProjectContext.Provider>
  );
  return (
    <div className='background create-project-background'>
      <main className='create-project-shell'>
        <Link to='/'>Home</Link>
        <PixelPanel>
          <h1>Private project</h1>
          <code>{name}</code>
          <p>Enter the project password to view its files and history.</p>
          <form className='pixel-dialog-form' onSubmit={unlock}>
            <label><span>Project password</span>
              <input type='password' autoFocus autoComplete='current-password' maxLength={1024}
                value={password} onChange={event => setPassword(event.target.value)} required />
            </label>
            {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
            <PixelButton primary type='submit' disabled={busy || !password}>
              {busy ? 'Unlocking…' : 'Unlock project'}
            </PixelButton>
          </form>
        </PixelPanel>
      </main>
    </div>
  );
}
