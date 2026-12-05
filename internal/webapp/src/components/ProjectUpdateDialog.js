import React from 'react';
import ModalUpdate from './ModalUpdate';

const resolutions = [
  [1, 'Incoming'],
  [2, 'Delete'],
  [3, 'Keep local'],
];

function ResolutionButtons({ selected, onChoose }) {
  return (
    <div className='buttonsFoldersFiles'>
      {resolutions.map(([action, label]) => (
        <div className='centerButtonConflict' key={action}>
          <span>{label}</span>
          <button
            type='button'
            aria-label={label}
            aria-pressed={selected === action}
            onClick={() => onChoose(action)}
            className={selected === action ? 'buttonConflictGreen' : 'buttonConflict'}
          />
        </div>
      ))}
    </div>
  );
}

export default function ProjectUpdateDialog({ open, projectState, onClose, onChooseResolution, onUpdate }) {
  const { state, conflicts, error } = projectState;
  return (
    <ModalUpdate isOpen={open} closeModal={onClose}>
      <div className='modalFlex width60'>
        {state === 351 ? (
          <>
            <div>
              <h1 className='headerUpdate'>Need Update</h1>
              <div className='gap10'>
                {Object.entries(conflicts.files).map(([folder, files]) => (
                  <div className='folderFilesDiv' key={folder}>
                    <h2>{folder}/</h2>
                    <div className='filesListFolderFiles'>
                      {files.map(({ filename, action }, index) => (
                        <div key={filename} className='fileLineFolderFiles'>
                          <span>{filename}</span>
                          <ResolutionButtons
                            selected={action}
                            onChoose={choice => onChooseResolution(folder, index, choice)}
                          />
                        </div>
                      ))}
                    </div>
                  </div>
                ))}
                {conflicts.folders.map(({ foldername, action }, index) => (
                  <div key={foldername} className='folderLineFolder'>
                    <span>{foldername}</span>
                    <ResolutionButtons
                      selected={action}
                      onChoose={choice => onChooseResolution(null, index, choice)}
                    />
                  </div>
                ))}
              </div>
            </div>
            {error && <p role='alert'>{error}</p>}
            <h1 onClick={onUpdate} className='updateButton'>Update</h1>
          </>
        ) : (
          error ? <p role='alert'>{error}</p> : <h1 className='titleCenter'>Latest Version</h1>
        )}
      </div>
    </ModalUpdate>
  );
}
