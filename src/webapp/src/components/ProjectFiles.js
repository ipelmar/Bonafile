import React from 'react';
import '../css/worktree.css';
import PixelIcon from './PixelIcon';

function parentPath(path) {
  const entry = path.endsWith('\\') ? path.slice(0, -1) : path;
  return entry.slice(0, entry.lastIndexOf('\\') + 1);
}

function fileType(path) {
  const name = path.split(/[\\/]/).pop() || path;
  const dot = name.lastIndexOf('.');
  return dot > 0 && dot < name.length - 1 ? name.slice(dot + 1).toUpperCase() : 'FILE';
}

export default function ProjectFiles({ files, directories, currentPath, unstaged = [], onOpenFolder, onOpenFile }) {
  const folders = new Set(directories);
  const entries = files.filter(path => parentPath(path) === currentPath);

  return (
    <div className='folderList'>
      {currentPath && (
        <button type='button' onClick={() => onOpenFolder(parentPath(currentPath))} className='project-entry project-entry-parent'>
          <PixelIcon name='previous' />
          <span>Parent folder</span>
        </button>
      )}
      {entries.length === 0 && (
        <div className='ListOfPatchesNo marginAuto'>
          <h1 className='ListOfPatchesNoText'>[ Empty ]</h1>
        </div>
      )}
      {entries.map(path => {
        const name = path.slice(currentPath.length);
        const relative = path.replaceAll('\\', '/');
        const changed = unstaged.some(change => change.path === relative || change.path.startsWith(relative + '/'));
        const dirtyClass = changed ? 'worktree-unstaged' : '';
        if (folders.has(path)) {
          return (
            <button type='button' onClick={() => onOpenFolder(path + '\\')} className='project-entry' key={path}>
              <PixelIcon name='folder' size={24} className='project-entry-icon' />
              <span className={`project-entry-name ${dirtyClass}`}>{name}</span>
              {changed ? <small className='project-entry-status'>Modified</small> : <small className='project-entry-type'>Folder</small>}
            </button>
          );
        }

        return (
          <button type='button' onClick={() => onOpenFile(path)} className='project-entry project-entry-file' key={path}
            aria-label={`Open ${name}, ${fileType(name)} file`}>
            <span className={`project-entry-name ${dirtyClass}`}>{name}</span>
            {changed ? <small className='project-entry-status'>Modified</small> : <small className='project-entry-type'>{fileType(name)}</small>}
          </button>
        );
      })}
    </div>
  );
}
