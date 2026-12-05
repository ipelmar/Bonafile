import React from 'react';
import '../css/worktree.css';
import { ReactComponent as DocumentIcon } from '../assets/document-svgrepo-com.svg';
import { ReactComponent as FolderIcon } from '../assets/folder-svgrepo-com.svg';

function parentPath(path) {
  const entry = path.endsWith('\\') ? path.slice(0, -1) : path;
  return entry.slice(0, entry.lastIndexOf('\\') + 1);
}

export default function ProjectFiles({ files, directories, currentPath, unstaged = [], onOpenFolder, onOpenFile }) {
  const folders = new Set(directories);
  const entries = files.filter(path => parentPath(path) === currentPath);

  return (
    <div className='folderList'>
      {currentPath && (
        <div onClick={() => onOpenFolder(parentPath(currentPath))} className='FileLine'>
          <span className='FileText'>..</span>
          <span className='FileText'>Go Back</span>
        </div>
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
            <div onClick={() => onOpenFolder(path + '\\')} className='DirLine' key={path}>
              <div className='centerFileLine'>
                <FolderIcon className='marginAuto fileSvgFolderLine' width={40} height={40} />
                <span className={`FileText marginAuto ${dirtyClass}`}>{name}</span>
              </div>
              <span className='FileText'>Date</span>
            </div>
          );
        }

        return (
          <div onClick={() => onOpenFile(path)} className='FileLine' key={path}>
            <div className='centerFileLine'>
              <DocumentIcon className='marginAuto fileSvgFileLine' width={40} height={40} />
              <span className={`marginAuto FileText ${dirtyClass}`}>{name}</span>
            </div>
            <span className='FileText'>Date</span>
          </div>
        );
      })}
    </div>
  );
}
