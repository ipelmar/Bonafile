import { EntranceBox } from '../components/PixelUI';
import React, { useEffect } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import PixelIcon from '../components/PixelIcon';

import { guides } from './helpGuides';

function openTopic(id) {
  const topic = document.getElementById(id);
  topic?.focus({ preventScroll: true });
  topic?.scrollIntoView?.({ block: 'start' });
}

export default function HelpPage() {
  const navigate = useNavigate();
  const { hash } = useLocation();
  useEffect(() => {
    if (hash) openTopic(hash.slice(1));
  }, [hash]);
  return (
    <div className='background help-background'>
      <main className='help-shell'>
        <header className='help-topbar'>
          <button type='button' className='help-back-button' onClick={() => navigate(-1)}>
            <PixelIcon name='previous' size={18} /> Back
          </button>
          <div className='help-title'><PixelIcon name='sparkle' size={22} /><h1>Help</h1></div>
          <button type='button' onClick={() => navigate('/settings')}>Settings</button>
        </header>
        <nav className='help-topics' aria-label='Help topics'>
          {guides.map(guide => (
            <button key={guide.id} type='button' onClick={() => openTopic(guide.id)}>
              {guide.title}
            </button>
          ))}
        </nav>
        <section className='help-grid' aria-label='Bonafile guides'>
          {guides.map((guide, index) => (
            <EntranceBox as='article' order={Math.min(index, 5)} id={guide.id} tabIndex={-1}
              aria-labelledby={`${guide.id}-title`} className={`help-card${guide.wide ? ' help-card-wide' : ''}`} key={guide.id}>
              <h2 id={`${guide.id}-title`}><PixelIcon name={guide.icon} size={20} />{guide.title}</h2>
              <p className='help-intro'>{guide.intro}</p>
              <dl>
                {guide.points.map(([term, description]) => (
                  <div key={term}><dt>{term}</dt><dd>{description}</dd></div>
                ))}
              </dl>
            </EntranceBox>
          ))}
        </section>
      </main>
    </div>
  );
}
