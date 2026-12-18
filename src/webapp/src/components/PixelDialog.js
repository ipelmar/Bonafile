import React, { useEffect, useRef } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import { createPortal } from 'react-dom';

export function useDialogMotion() {
  const reduced = useReducedMotion();
  return {
    backdrop: {
      initial: { opacity: 0 }, animate: { opacity: 1 },
      transition: { duration: 0.18 },
    },
    panel: {
      initial: reduced ? { opacity: 0 } : { opacity: 0, y: 10, scale: 0.965 },
      animate: { opacity: 1, y: 0, scale: 1 },
      transition: { duration: 0.27, ease: [0.2, 0.75, 0.25, 1] },
    },
  };
}

export default function PixelDialog({ title, onClose, children, className = '', headerActions = null, portal = false, closeOnLeft = false, backdropClassName = '' }) {
  const { backdrop, panel } = useDialogMotion();
  const dialogRef = useRef(null);

  useEffect(() => {
    const element = dialogRef.current;
    const previous = document.activeElement;
    if (!element.contains(previous)) element.focus({ preventScroll: true });
    return () => {
      if (previous?.isConnected && !element.contains(previous)) previous.focus({ preventScroll: true });
    };
  }, []);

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
      {...backdrop}
      exit={{ opacity: 0 }}
    >
      <motion.section
        ref={dialogRef}
        tabIndex={-1}
        role='dialog'
        aria-modal='true'
        aria-labelledby='pixel-dialog-title'
        className={`pixel-dialog worktree-panel ${className}`}
        onMouseDown={event => event.stopPropagation()}
        {...panel}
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
