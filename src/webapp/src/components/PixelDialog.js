import React, { useEffect } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import { createPortal } from 'react-dom';

export default function PixelDialog({ title, onClose, children, className = '', headerActions = null, portal = false, closeOnLeft = false, backdropClassName = '' }) {
  const reduceMotion = useReducedMotion();

  useEffect(() => {
    const closeOnEscape = event => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', closeOnEscape);
    return () => window.removeEventListener('keydown', closeOnEscape);
  }, [onClose]);

  const dialog = (
    <motion.div
      className={`pixel-dialog-backdrop ${backdropClassName}`.trim()}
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
          {closeOnLeft && <button type='button' className='pixel-dialog-close' onClick={onClose} aria-label='Close dialog'>×</button>}
          <h2 id='pixel-dialog-title'>{title}</h2>
          {headerActions}
          {!closeOnLeft && <button type='button' className='pixel-dialog-close' onClick={onClose} aria-label='Close dialog'>×</button>}
        </header>
        {children}
      </motion.section>
    </motion.div>
  );

  return portal ? createPortal(dialog, document.body) : dialog;
}
