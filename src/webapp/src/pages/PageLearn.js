import React from 'react';
import PixelIcon from '../components/PixelIcon';

const steps = [
  {
    icon: 'project',
    title: 'Start in a local folder',
    description: 'Create a project from files on your machine. Stage and commit changes as you work.',
  },
  {
    icon: 'branch',
    title: 'Share changes with peers',
    description: 'Publish a commit for review. IPFS lets peers fetch the patches that make up the project history.',
  },
  {
    icon: 'team',
    title: 'Review together',
    description: 'Use your wallet to vote on proposed changes. Approved proposals become part of the shared history.',
  },
];

export default function PageLearn({ sectionRef }) {
  return (
    <section className='landing-learn landing-container' ref={sectionRef} tabIndex={-1} aria-labelledby='landing-learn-title'>
      <h2 id='landing-learn-title'>How it works</h2>
      <div className='landing-learn-grid'>
        {steps.map(({ icon, title, description }) => (
          <article key={icon}>
            <PixelIcon name={icon} size={23} />
            <h3>{title}</h3>
            <p>{description}</p>
          </article>
        ))}
      </div>
    </section>
  );
}
