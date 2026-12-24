import React, { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { PrivateProjectLock } from '../components/PrivateProjectGate';
import { privateLabel } from '../utils/privateProjects';
import WorktreePanel from '../components/WorktreePanel';
import { localAPI } from '../utils/localAPI';

export default function LocalCheckout() {
  const { projectName: name } = useParams();
  const [projects, setProjects] = useState([]);
  const [error, setError] = useState('');
  useEffect(() => {
    if (!name) localAPI('getLocalProjects').then(data => setProjects(data.projects || [])).catch(err => setError(err.message));
  }, [name]);
  return <main className="create-project-shell"><header className="create-project-header">
    <Link to="/">Home</Link><h1>{name ? privateLabel(name) : 'Local checkouts'}</h1>{name && <Link to="/local">All checkouts</Link>}
  <PrivateProjectLock /></header>{name ? <WorktreePanel key={name} name={name} /> : <section className="worktree-panel">
    {projects.map(project => <p key={project}><Link to={'/local/'+encodeURIComponent(project)}>{privateLabel(project)}</Link></p>)}
    {error && <p role="alert">{error}</p>}
  </section>}</main>;
}
