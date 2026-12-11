import React from 'react';
import { useNavigate } from 'react-router-dom';
import PixelIcon from '../components/PixelIcon';

const guides = [
  {
    icon: 'folder', title: 'Local changes', size: 'help-card-wide',
    points: [
      ['Unstaged', 'Select files and stage them.'],
      ['Staged', 'Commit selected files, or add them to your last commit.'],
      ['Publish', 'Request review to add a local commit to shared history.'],
    ],
  },
  {
    icon: 'branch', title: 'Branches',
    points: [
      ['Checkout', 'Switches branch and updates the files in your project folder.'],
      ['Branch', 'Creates a branch in the same repository.'],
      ['Fork', 'Creates a separate project from the current snapshot.'],
    ],
  },
  {
    icon: 'merge', title: 'Reviews',
    points: [
      ['Vote', 'Any voting-power holder can approve a commit or merge.'],
      ['Weight', 'Your voting power determines your vote weight and is not spent.'],
      ['Acceptance', 'A majority of voting power accepts the review automatically.'],
    ],
  },
  {
    icon: 'team', title: 'Voting power',
    points: [
      ['Transfer', 'Send a voting-power token to another reviewer.'],
      ['Distribution', 'Contributors can share voting power with their project team.'],
      ['Claim', 'Claim tokens assigned to you when a distribution is available.'],
    ],
  },
];

export default function HelpPage() {
  const navigate = useNavigate();
  return (
    <div className='background help-background'>
      <main className='help-shell'>
        <header className='help-topbar'>
          <button type='button' className='help-back-button' onClick={() => navigate(-1)}>
            <PixelIcon name='previous' size={18} /> Back
          </button>
          <div className='help-title'><PixelIcon name='sparkle' size={22} /><h1>Help</h1></div>
          <span />
        </header>
        <section className='help-grid' aria-label='Bonafile guides'>
          {guides.map(guide => (
            <article className={`help-card ${guide.size || ''}`} key={guide.title}>
              <h2><PixelIcon name={guide.icon} size={20} />{guide.title}</h2>
              <dl>
                {guide.points.map(([term, description]) => (
                  <div key={term}><dt>{term}</dt><dd>{description}</dd></div>
                ))}
              </dl>
            </article>
          ))}
        </section>
      </main>
    </div>
  );
}
