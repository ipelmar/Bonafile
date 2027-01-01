import React from 'react';
import PixelIcon from './PixelIcon';

const options = [
  { value: 'public', title: 'Public', hint: 'Share files and history with everyone.', icon: 'project' },
  { value: 'private', title: 'Private', hint: 'Protect files and history with a password.', icon: 'lock' },
  { value: 'local', title: 'Local checkout only', hint: 'Work without registering on the blockchain.', icon: 'folder' },
];

export default function ProjectSetupOptions({ value, onChange }) {
  return <fieldset className='create-visibility'>
    <legend>Project type</legend>
    <div className='create-visibility-options create-project-types'>
      {options.map(option => <label className='create-visibility-choice' key={option.value}>
        <input type='radio' name='project-type' value={option.value} checked={value === option.value}
          aria-label={option.title} onChange={() => onChange(option.value)} />
        <span className='create-visibility-card'>
          <PixelIcon name={option.icon} size={21} />
          <span><strong>{option.title}</strong><small>{option.hint}</small></span>
          <span className='create-visibility-marker' aria-hidden='true' />
        </span>
      </label>)}
    </div>
  </fieldset>;
}
