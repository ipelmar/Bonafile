import React from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import '../css/worktree.css';

export const pixelSpring = { type: 'spring', stiffness: 320, damping: 24 };
export const pixelMotion = { type: 'tween', duration: 0.07, ease: 'easeOut' };

export function PixelPanel({ as = 'section', className = '', children, ...props }) {
  const reduceMotion = useReducedMotion();
  const Panel = motion[as];

  return (
    <Panel
      {...props}
      className={`worktree-panel ${className}`}
      initial={reduceMotion ? false : { opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      transition={reduceMotion ? { duration: 0 } : pixelSpring}
    >
      {children}
    </Panel>
  );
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
      whileHover={animate ? { y: -2, transition: { duration: 0.08 } } : undefined}
      whileTap={animate ? { y: 0, scale: 0.97, transition: { duration: 0.06 } } : undefined}
      transition={pixelMotion}
    />
  );
}
