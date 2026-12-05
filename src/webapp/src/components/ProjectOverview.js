import React from 'react';
import { useNavigate } from 'react-router-dom';
import AddressAvatar from './AddressAvatar';
import PixelIcon from './PixelIcon';
import { formatAddress } from '../utils/formatAddress';

export default function ProjectOverview({ name, description, changes = [], participants = [], maintainer }) {
  const navigate = useNavigate();
  const [repository, branch = 'main'] = name.split('@', 2);
  const people = [...participants].sort((left, right) => {
    if (left.address.toLowerCase() === maintainer?.toLowerCase()) return -1;
    if (right.address.toLowerCase() === maintainer?.toLowerCase()) return 1;
    return 0;
  });

  return (
    <section className='project-overview' aria-label='Project overview'>
      <article className='project-about-card'>
        <div className='project-card-kicker'><PixelIcon name='project' /> Repository</div>
        <h2 title={repository}>{repository}</h2>
        <p className='project-description'>{description || 'No project description yet. Add a short introduction to the project README to show it here.'}</p>
        <div className='project-stats'>
          <span><PixelIcon name='branch' /><strong>{branch}</strong><small>branch</small></span>
          <span><PixelIcon name='commit' /><strong>{changes.length}</strong><small>{changes.length === 1 ? 'revision' : 'revisions'}</small></span>
          <span><PixelIcon name='team' /><strong>{participants.length}</strong><small>{participants.length === 1 ? 'contributor' : 'contributors'}</small></span>
        </div>
      </article>

      <article className='project-people-card'>
        <div className='project-card-kicker'><PixelIcon name='team' /> Project team</div>
        <p className='project-team-caption'>Maintainers and contributors</p>
        {people.length ? (
          <ul className='project-people-list'>
            {people.map(({ address, balance }) => {
              const isMaintainer = address.toLowerCase() === maintainer?.toLowerCase();
              return (
                <li key={address}>
                  <button type='button' className='project-person' onClick={() => navigate(`/${address}`)}>
                    <AddressAvatar address={address} size={34} />
                    <span className='project-person-name'>{formatAddress(address, 6, 4)}</span>
                    <span className={isMaintainer ? 'project-person-role is-maintainer' : 'project-person-role'}>
                      {isMaintainer ? 'Maintainer' : 'Contributor'}
                    </span>
                    {balance !== undefined && <small className='project-person-votes'>{balance} VP</small>}
                  </button>
                </li>
              );
            })}
          </ul>
        ) : <p className='project-team-empty'>Contributor details are unavailable.</p>}
      </article>
    </section>
  );
}
