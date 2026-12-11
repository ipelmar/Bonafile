import { localAPI } from '../utils/localAPI';
import React, { useCallback, useState, useEffect } from 'react';
import { motion } from 'framer-motion';
import { useNavigate } from 'react-router-dom';
import { useWallet } from '../utils/WalletContext';
import PixelIcon from '../components/PixelIcon';
import AddressAvatar from '../components/AddressAvatar';
import { formatAddress } from '../utils/formatAddress';
import { pixelMotion } from '../components/PixelUI';
import HelpButton from '../components/HelpButton';

function ProjectShelf({ title, icon, projects, emptyMessage, offset, onPage, onOpen }) {
  const visible = projects.slice(offset, offset + 4);
  const canGoBack = offset > 0;
  const canGoForward = offset + 4 < projects.length;

  return (
    <section className='home-shelf'>
      <header className='home-shelf-heading'>
        <div className='home-section-title'><PixelIcon name={icon} size={24} /><h2>{title}</h2><span>{projects.length}</span></div>
        <div className='home-shelf-pagination'>
          <button type='button' aria-label={`Previous ${title}`} disabled={!canGoBack} onClick={() => onPage(-4)}><PixelIcon name='previous' /></button>
          <button type='button' aria-label={`Next ${title}`} disabled={!canGoForward} onClick={() => onPage(4)}><PixelIcon name='next' /></button>
        </div>
      </header>
      {visible.length ? (
        <div className='home-project-list'>
          {visible.map(project => (
            <motion.button type='button' className='home-project-card' key={project.name}
              onClick={() => onOpen(project.name)}
              whileHover={{ y: -2 }} whileTap={{ scale: 0.97 }} transition={pixelMotion}>
              <span className='home-project-mark'><PixelIcon name='folder' size={20} /></span>
              <span className='home-project-name' title={project.name}>{project.name}</span>
              <span className='home-project-stat'><PixelIcon name='team' size={16} />{project.participants}</span>
              <span className='home-project-stat'><PixelIcon name='commit' size={16} />{project.changes}</span>
            </motion.button>
          ))}
        </div>
      ) : <p className='home-empty-state'>{emptyMessage}</p>}
    </section>
  );
}

function Home() {
  const { contract, account } = useWallet();
  const navigate = useNavigate();
  const [offsets, setOffsets] = useState({ popular: 0, local: 0 });
  const [lastProjects, setLastProjects] = useState({ popular: [], local: [] });

  const getLastProjects = useCallback(async () => {
    if (!contract) return;
    try {
      const [onChain = [], localResponse] = await Promise.all([
        contract.getLastProjects(),
        localAPI('getLocalProjects'),
      ]);
      const localNames = Array.isArray(localResponse?.projects) ? localResponse.projects : [];
      const summarize = async projectName => {
        const [changes, participants] = await Promise.all([
          contract.getChangesOrProposals(projectName, true),
          contract.getParticipants(projectName),
        ]);
        return { name: projectName, participants: participants.length, changes: changes.length };
      };
      const [localProjects, popularProjects] = await Promise.all([
        Promise.all(localNames.map(summarize)),
        Promise.all(onChain.filter(name => !localNames.includes(name)).map(summarize)),
      ]);
      setLastProjects({ popular: popularProjects, local: localProjects });
    } catch (error) {
      console.error('Could not load project list:', error);
      setLastProjects({ popular: [], local: [] });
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
            <HelpButton />
            <button type='button' className='home-account' onClick={() => navigate(`/${account}`)}>
              <AddressAvatar address={account} size={38} />
              <span><small>Connected wallet</small><strong>{formatAddress(account, 6, 4)}</strong></span>
            </button>
          </div>
        </header>

        <section className='home-welcome'>
          <div className='home-welcome-copy'>
            <span className='home-eyebrow'>OPEN REPOSITORIES · SHARED OWNERSHIP</span>
            <h1>Build in the open.<br /><em>Keep it yours.</em></h1>
            <p>Explore community projects or continue where you left off.</p>
          </div>
          <button type='button' className='home-create-button' onClick={() => navigate('/createNewProject')}>
            <PixelIcon name='project' size={22} /> Create a project <PixelIcon name='next' size={18} />
          </button>
        </section>

        <div className='home-shelves'>
          <ProjectShelf title='Your checkouts' icon='folder' projects={lastProjects.local}
            emptyMessage='Your local projects will appear here.' offset={offsets.local}
            onPage={amount => changePage('local', amount)} onOpen={name => navigate(`/project/${encodeURIComponent(name)}`)} />
          <ProjectShelf title='Community projects' icon='sparkle' projects={lastProjects.popular}
            emptyMessage='No other projects have been published yet.' offset={offsets.popular}
            onPage={amount => changePage('popular', amount)} onOpen={name => navigate(`/project/${encodeURIComponent(name)}`)} />
        </div>
      </main>
    </div>
  );
}

export default Home;
