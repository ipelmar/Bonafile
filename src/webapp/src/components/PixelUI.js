import React from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import '../css/worktree.css';

export const pixelMotion = { type: 'tween', duration: 0.07, ease: 'easeOut' };

// Animate the panel itself so its border and loading state enter together.
// The final transform is identity, keeping pixel borders sharp at rest.
export function EntranceBox({ as = 'section', order = 0, ...props }) {
  const reduced = useReducedMotion();
  const Box = motion[as];
  const delay = reduced ? 0 : order * 0.065;
  return (
    <Box
      {...props}
      initial={reduced ? { opacity: 0 } : { opacity: 0, scale: 0.92, y: 14 }}
      animate={{ opacity: 1, scale: 1, y: 0 }}
      transition={{
        opacity: { delay, duration: reduced ? 0.28 : 0.42, ease: 'easeOut' },
        scale: { delay, type: 'spring', stiffness: 245, damping: 19 },
        y: { delay, duration: 0.46, ease: [0.2, 0.75, 0.25, 1] },
      }}
    />
  );
}

export function PixelPanel({ className = '', ...props }) {
  return <EntranceBox {...props} className={`worktree-panel ${className}`} />;
}

export function PixelButton({ primary = false, className = '', type = 'button', disabled, ...props }) {
  const reduceMotion = useReducedMotion();
  const animate = !disabled && !reduceMotion;

  return (
    <motion.button
      {...props}
      type={type}
      disabled={disabled}
      className={`pixel-button ${primary ? 'pixel-button-primary' : ''} ${className}`}
      style={{ gap: '0.45rem' }}
      whileHover={animate ? { y: -2, transition: { duration: 0.08 } } : undefined}
      whileTap={animate ? { y: 0, scale: 0.97, transition: { duration: 0.06 } } : undefined}
      transition={pixelMotion}
    />
  );
}
