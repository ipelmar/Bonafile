import React, { useEffect } from 'react';
import { motion, useReducedMotion } from 'framer-motion';

export default function PixelDialog({ title, onClose, children, className = '' }) {
  const reduceMotion = useReducedMotion();

  useEffect(() => {
    const closeOnEscape = event => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', closeOnEscape);
    return () => window.removeEventListener('keydown', closeOnEscape);
  }, [onClose]);

  return (
    <motion.div
      className='pixel-dialog-backdrop'
      onMouseDown={event => { if (event.target === event.currentTarget) onClose(); }}
      initial={reduceMotion ? false : { opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={{ opacity: 0 }}
    >
      <motion.section
        role='dialog'
        aria-modal='true'
        aria-labelledby='pixel-dialog-title'
        className={`pixel-dialog worktree-panel ${className}`}
        onMouseDown={event => event.stopPropagation()}
        initial={reduceMotion ? false : { opacity: 0, y: 12, scale: 0.98 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        exit={{ opacity: 0, y: 8 }}
      >
        <header className='worktree-heading'>
          <h2 id='pixel-dialog-title'>{title}</h2>
          <button type='button' className='pixel-dialog-close' onClick={onClose} aria-label='Close dialog'>×</button>
        </header>
        {children}
      </motion.section>
    </motion.div>
  );
}
