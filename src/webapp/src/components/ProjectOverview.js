import React from 'react';
import { useNavigate } from 'react-router-dom';
import AddressAvatar from './AddressAvatar';
import PixelIcon from './PixelIcon';
import { formatAddress } from '../utils/formatAddress';

function TeamMember({ member, role, featured = false, onOpen }) {
  return (
    <button type='button' className={`project-person ${featured ? 'project-person-featured' : ''}`} onClick={() => onOpen(member.address)}>
      <AddressAvatar address={member.address} size={featured ? 42 : 30} />
      <span className='project-person-copy'>
        <strong>{formatAddress(member.address, 6, 4)}</strong>
        <small>{role}</small>
      </span>
      {member.balance !== undefined && <span className='project-person-votes'>{member.balance} VP</span>}
    </button>
  );
}

export default function ProjectOverview({ name, description, changes = [], participants = [], maintainer }) {
  const navigate = useNavigate();
  const [repository, branch = 'main'] = name.split('@', 2);
  const maintainerAddress = maintainer || participants[0]?.address || '';
  const maintainerMember = participants.find(person => person.address.toLowerCase() === maintainerAddress.toLowerCase())
    || (maintainerAddress ? { address: maintainerAddress } : null);
  const contributors = participants.filter(person => person.address.toLowerCase() !== maintainerAddress.toLowerCase());
  const openProfile = address => navigate(`/${address}`);

  return (
    <section className='project-overview' aria-label='Project overview'>
      <article className='project-about-card'>
        <header className='project-about-heading'>
          <div className='project-card-kicker'><PixelIcon name='project' size={19} /> Repository</div>
        </header>
        <h2 title={repository}>{repository}</h2>
        <p className='project-description'>{description || 'No description.'}</p>
        <div className='project-stats'>
          <span><PixelIcon name='branch' /><strong>{branch}</strong><small>branch</small></span>
          <span><PixelIcon name='commit' /><strong>{changes.length}</strong><small>{changes.length === 1 ? 'revision' : 'revisions'}</small></span>
          <span><PixelIcon name='team' /><strong>{participants.length}</strong><small>{participants.length === 1 ? 'member' : 'members'}</small></span>
        </div>
      </article>

      <article className='project-people-card'>
        <header className='project-team-heading'>
          <div className='project-card-kicker'><PixelIcon name='team' size={19} /> Project team</div>
          <span className='project-team-count'>{participants.length}</span>
        </header>
        {maintainerMember ? (
          <TeamMember member={maintainerMember} role='Maintainer' featured onOpen={openProfile} />
        ) : <p className='project-team-empty'>Maintainer details are unavailable.</p>}
        {contributors.length > 0 && (
          <details className='project-contributors-disclosure'>
            <summary><span>Contributors</span><span>{contributors.length}</span></summary>
            <ul className='project-contributors-list'>
              {contributors.map(member => (
                <li key={member.address}>
                  <TeamMember member={member} role='Contributor' onOpen={openProfile} />
                </li>
              ))}
            </ul>
          </details>
        )}
      </article>
    </section>
  );
}
