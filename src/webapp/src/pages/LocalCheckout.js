import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { PrivateProjectLock } from '../components/PrivateProjectGate';
import { privateLabel } from '../utils/privateProjects';
import WorktreePanel from '../components/WorktreePanel';
import { PixelButton, PixelPanel } from '../components/PixelUI';
import PixelIcon from '../components/PixelIcon';
import HelpButton from '../components/HelpButton';
import HomeSvg from '../assets/home.svg';
import { localAPI } from '../utils/localAPI';
import useLiveUpdates from '../hooks/useLiveUpdates';
import './LocalCheckout.css';
import useSharedProject from '../hooks/useSharedProject';

function CheckoutRow({ name }) {
  const state = useSharedProject(name);
  const shared = state === 'shared';
  const detail = { shared: 'Shared repository · checked out here', local: 'Local working tree',
    checking: 'Checking repository…', unavailable: 'Repository unavailable · local access' }[state];
  return <li><Link className='checkout-link' to={(shared ? '/project/' : '/local/') + encodeURIComponent(name)}>
    <span className='checkout-folder'><PixelIcon name={shared ? 'project' : 'folder'} size={22} /></span>
    <span className='checkout-name'><strong>{privateLabel(name)}</strong><small>{detail}</small></span>
    <span className='checkout-open'>{shared ? 'Repository' : 'Open local'}<PixelIcon name='next' size={15} /></span>
  </Link></li>;
}

function RepositoryLink({ name }) {
  const state = useSharedProject(name);
  return state === 'shared' && <Link className='checkout-nav-box' to={'/project/' + encodeURIComponent(name)}>
    <PixelIcon name='project' size={18} />Repository
  </Link>;
}

function CheckoutList() {
  const [projects, setProjects] = useState(null);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const request = useRef(0);
  const refresh = useCallback(async () => {
    const current = ++request.current;
    try {
      const data = await localAPI('getLocalProjects');
      if (current === request.current) { setProjects(data.projects || []); setError(''); }
    } catch (err) { if (current === request.current) setError(err.message); }
  }, []);
  useEffect(() => {
    refresh();
    window.addEventListener('focus', refresh);
    return () => { ++request.current; window.removeEventListener('focus', refresh); };
  }, [refresh]);
  // An empty project name subscribes to every checkout change.
  useLiveUpdates('', null, refresh);
  const filtered = (projects || []).filter(name => privateLabel(name).toLowerCase().includes(query.trim().toLowerCase()))
    .sort((a, b) => privateLabel(a).localeCompare(privateLabel(b)));
  return <PixelPanel className='checkout-list-panel'>
    <header className='checkout-list-heading'>
      <div><PixelIcon name='folder' size={20} /><h2>On this device</h2>{projects && <span className='checkout-count'>{projects.length}</span>}</div>
      {projects?.length > 0 && <input type='search' aria-label='Find a checkout' placeholder='Find a checkout…' value={query} onChange={event => setQuery(event.target.value)} />}
    </header>
    {error && <div className='checkout-notice'><p role='alert'>{error}</p><PixelButton onClick={refresh}>Try again</PixelButton></div>}
    {!projects && !error && <div className='checkout-empty' role='status'><span className='project-head-spinner' aria-hidden='true' />Loading checkouts…</div>}
    {projects?.length === 0 && <div className='checkout-empty'>
      <PixelIcon name='folder' size={28} /><h3>No local checkouts yet</h3><p>Create a project or clone one from its repository page.</p><Link className='pixel-button' to='/'>Browse projects<PixelIcon name='next' size={15} /></Link>
    </div>}
    {projects?.length > 0 && (filtered.length ? <ul className='checkout-list'>
      {filtered.map(name => <CheckoutRow key={name} name={name} />)}
    </ul> : <p className='checkout-empty' role='status'>No checkouts match “{query}”.</p>)}
  </PixelPanel>;
}

export default function LocalCheckout() {
  const { projectName: name } = useParams();
  return <div className='background local-checkout-background'><main className='local-checkout-shell'>
    <header className='local-checkout-nav'>
      <Link to='/' className='checkout-nav-box' aria-label='Home'><img src={HomeSvg} alt='' /></Link>
      <div className='checkout-nav-box checkout-page-title'><PixelIcon name='folder' size={20} /><h1>{name ? privateLabel(name) : 'Local checkouts'}</h1></div>
      {name && <Link className='checkout-nav-box' to='/local'><PixelIcon name='previous' size={15} />Checkouts</Link>}
      {name && <RepositoryLink name={name} />}
      <PrivateProjectLock /><HelpButton />
    </header>
    {name ? <WorktreePanel key={name} name={name} /> : <CheckoutList />}
  </main></div>;
}
