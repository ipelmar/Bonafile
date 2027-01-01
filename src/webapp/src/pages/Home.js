import { isPrivateProject, privateLabel } from '../utils/privateProjects';
import { localAPI } from '../utils/localAPI';
import React, { useCallback, useState, useEffect } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import { useNavigate } from 'react-router-dom';
import { useWallet } from '../utils/WalletContext';
import PixelIcon from '../components/PixelIcon';
import AddressAvatar from '../components/AddressAvatar';
import { formatAddress } from '../utils/formatAddress';
import { EntranceBox, pixelMotion } from '../components/PixelUI';
import HelpButton from '../components/HelpButton';

function ProjectShelf({ order, title, icon, projects, loading, emptyMessage, offset, onPage, onOpen }) {
  const reduceMotion = useReducedMotion();
  const visible = projects.slice(offset, offset + 4);
  const canGoBack = offset > 0;
  const canGoForward = offset + 4 < projects.length;

  return (
    <EntranceBox order={order} className='home-shelf'>
      <header className='home-shelf-heading'>
        <div className='home-section-title'><PixelIcon name={icon} size={24} /><h2>{title}</h2><span>{loading ? '…' : projects.length}</span></div>
        <div className='home-shelf-pagination'>
          <button type='button' aria-label={`Previous ${title}`} disabled={!canGoBack} onClick={() => onPage(-4)}><PixelIcon name='previous' /></button>
          <button type='button' aria-label={`Next ${title}`} disabled={!canGoForward} onClick={() => onPage(4)}><PixelIcon name='next' /></button>
        </div>
      </header>
      {loading ? (
        <div className='shelf-loading' role='status' aria-label={`Loading ${title}`}>
          <span className='project-head-spinner' /><span /><span />
        </div>
      ) : visible.length ? (
        <div className='home-project-list'>
          {visible.map((project, index) => (
            <motion.button type='button' className='home-project-card' key={project.name}
              onClick={() => onOpen(project.name)}
              style={{ '--reveal-index': index }} transition={pixelMotion}
              whileHover={reduceMotion ? undefined : { y: -2, transition: pixelMotion }}
              whileTap={reduceMotion ? undefined : { y: 0, scale: 0.97, transition: pixelMotion }}>
              <span className='home-project-mark'><PixelIcon name='folder' size={20} /></span>
              <span className='home-project-name' title={project.name}>{privateLabel(project.name)}{isPrivateProject(project.name) && <> · Private</>}</span>
              <span className='home-project-stat'><PixelIcon name='team' size={16} />{project.participants}</span>
              <span className='home-project-stat'><PixelIcon name='commit' size={16} />{project.changes}</span>
            </motion.button>
          ))}
        </div>
      ) : <p className='home-empty-state'>{emptyMessage}</p>}
    </EntranceBox>
  );
}

function Home() {
  const { contract, account } = useWallet();
  const navigate = useNavigate();
  const [offsets, setOffsets] = useState({ popular: 0, local: 0 });
  const [lastProjects, setLastProjects] = useState({ popular: null, local: null });
  const [localUnavailable, setLocalUnavailable] = useState(false);
  const [communityUnavailable, setCommunityUnavailable] = useState(false);

  const getLastProjects = useCallback(async () => {
    // Local checkouts should remain visible even when the wallet is not
    // connected, or when a read from an older/different contract deployment
    // fails. Load the local registry independently from community data.
    let localNames = [];
    let localLoaded = false;
    try {
      const localResponse = await localAPI('getLocalProjects');
      localNames = Array.isArray(localResponse?.projects) ? localResponse.projects : [];
      localLoaded = true;
      setLocalUnavailable(false);
    } catch (error) {
      console.error('Could not load local checkouts:', error);
      setLocalUnavailable(true);
    }

    const summarize = async projectName => {
      if (!contract) return { name: projectName, participants: 0, changes: 0 };
      const [changes, participants] = await Promise.allSettled([
        contract.getChangesOrProposals(projectName, true),
        contract.getParticipants(projectName),
      ]);
      return {
        name: projectName,
        participants: participants.status === 'fulfilled' ? participants.value.length : 0,
        changes: changes.status === 'fulfilled' ? changes.value.length : 0,
      };
    };

    // Publish local names as soon as they are known; a failing stats query
    // must not make a valid checkout disappear from the home page.
    const localProjects = await Promise.all(localNames.map(summarize));
    if (localLoaded) setLastProjects(current => ({ ...current, local: localProjects }));

    if (!contract || typeof contract.getLastProjects !== 'function') {
      setCommunityUnavailable(true);
      return;
    }
    try {
      const onChain = await contract.getLastProjects();
      const communityNames = Array.from(onChain || []).filter(name => !localNames.includes(name));
      const popularProjects = await Promise.all(communityNames.map(summarize));
      setLastProjects(current => ({ ...current, popular: popularProjects }));
      setCommunityUnavailable(false);
    } catch (error) {
      // Keep the last successful community list instead of replacing it with
      // an empty shelf when the RPC or contract ABI is temporarily unavailable.
      console.error('Could not load community projects:', error);
      setCommunityUnavailable(true);
    }
  }, [contract]);

  useEffect(() => { getLastProjects(); }, [getLastProjects]);

  function changePage(shelf, amount) {
    setOffsets(current => ({ ...current, [shelf]: Math.max(0, current[shelf] + amount) }));
  }

  return (
    <div className='background home-background'>
      <main className='home-shell'>
        <header className='home-topbar'>
          <div className='home-brand'><PixelIcon name='sparkle' size={27} /><span>Bonafile</span><small>COMMUNITY CODE</small></div>
          <div className='home-topbar-actions'>
            <button type='button' className='home-nav-button' onClick={() => navigate('/local')}>Local checkouts</button>
            <button type='button' className='home-nav-button' onClick={() => navigate('/settings')}>Settings</button>
            <HelpButton className='home-nav-button' />
            <button type='button' className='home-account home-nav-button' aria-label={`Profile for ${formatAddress(account, 6, 4)}`} title={account} onClick={() => navigate(`/${account}`)}>
              <AddressAvatar address={account} size={38} />
              <span><small>Connected wallet</small><strong>{formatAddress(account, 6, 4)}</strong></span>
            </button>
          </div>
        </header>

        <EntranceBox className='home-welcome'>
          <div className='home-welcome-copy'>
            <span className='home-eyebrow'>OPEN REPOSITORIES · SHARED OWNERSHIP</span>
            <h1>Build in the open.<br /><em>Keep it yours.</em></h1>
            <p>Explore community projects or continue where you left off.</p>
          </div>
          <button type='button' className='home-create-button' onClick={() => navigate('/createNewProject')}>
            <PixelIcon name='project' size={22} /> Create a project <PixelIcon name='next' size={18} />
          </button>
        </EntranceBox>

        <div className='home-shelves'>
          <ProjectShelf order={1} title='Your checkouts' icon='folder' projects={lastProjects.local ?? []} loading={!lastProjects.local && !localUnavailable}
            emptyMessage={localUnavailable ? 'Local client unavailable. Start Bonafile to load your checkouts.' : 'Your local projects will appear here.'} offset={offsets.local}
            onPage={amount => changePage('local', amount)} onOpen={name => navigate(`/project/${encodeURIComponent(name)}`)} />
          <ProjectShelf order={2} title='Community projects' icon='sparkle' projects={lastProjects.popular ?? []} loading={!lastProjects.popular && !communityUnavailable}
            emptyMessage={communityUnavailable ? 'Could not load community projects. Check your wallet network and contract connection.' : 'No other projects have been published yet.'} offset={offsets.popular}
            onPage={amount => changePage('popular', amount)} onOpen={name => navigate(`/project/${encodeURIComponent(name)}`)} />
        </div>
      </main>
    </div>
  );
}

export default Home;
