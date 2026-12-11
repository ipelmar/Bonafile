import React from 'react';
import { useNavigate } from 'react-router-dom';

export default function HelpButton({ className = '' }) {
  const navigate = useNavigate();
  return (
    <button
      type='button'
      className={`help-nav-button ${className}`}
      aria-label='Help and documentation'
      title='Help'
      onClick={() => navigate('/help')}
    >
      ?
    </button>
  );
}
