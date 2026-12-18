import { useDialogMotion } from './PixelDialog';
import React from 'react';
import { motion } from 'framer-motion';

const ModalChanges = ({ isOpen, closeModal, children }) => {
  const { backdrop, panel } = useDialogMotion();
  if (!isOpen) return null;

  return (
    <motion.div {...backdrop} onClick={closeModal} className="modal-overlay">
      <motion.div {...panel} onClick={e => {e.stopPropagation()}} className="modal-content">
        {children}
      </motion.div>
    </motion.div>
  );
};

export default ModalChanges;
