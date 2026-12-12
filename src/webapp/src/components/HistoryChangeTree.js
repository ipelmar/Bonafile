import React, { useEffect, useMemo, useState } from 'react';
import PixelIcon from './PixelIcon';

function changeKind(file) {
  const diff = String(file.diff || '');
  if (diff.includes('binary file added') || diff.includes('--- /dev/null')) return 'added';
  if (diff.includes('binary file deleted') || diff.includes('+++ /dev/null')) return 'removed';
  return 'modified';
}

function createTree(files) {
  const root = { directories: new Map(), files: [] };
  for (const file of files) {
    const parts = String(file.path || '').split('/').filter(Boolean);
    if (!parts.length) continue;
    let current = root;
    let path = '';
    for (const part of parts.slice(0, -1)) {
      path = path ? `${path}/${part}` : part;
      if (!current.directories.has(part)) {
        current.directories.set(part, { name: part, path, directories: new Map(), files: [] });
      }
      current = current.directories.get(part);
    }
    current.files.push({ ...file, kind: changeKind(file), name: parts.at(-1) });
  }
  return root;
}

function descendants(directory) {
  return [
    ...directory.files,
    ...Array.from(directory.directories.values()).flatMap(descendants),
  ];
}

function Counts({ files }) {
  const counts = files.reduce((result, file) => {
    result[file.kind] += 1;
    return result;
  }, { added: 0, modified: 0, removed: 0 });
  return (
    <span className='history-change-counts' aria-label={`${counts.added} added, ${counts.modified} changed, ${counts.removed} removed`}>
      {!!counts.added && <small className='is-added'>+{counts.added}</small>}
      {!!counts.modified && <small className='is-modified'>~{counts.modified}</small>}
      {!!counts.removed && <small className='is-removed'>−{counts.removed}</small>}
    </span>
  );
}

function FileRow({ file, selected, onSelect }) {
  const label = file.kind === 'added' ? 'Added' : file.kind === 'removed' ? 'Removed' : 'Changed';
  return (
    <li>
      <button type='button' className={`history-change-file${selected ? ' is-selected' : ''}`}
        onClick={() => onSelect(file)} title={file.path}>
        <span className={`history-change-kind is-${file.kind}`} aria-label={label}>{file.kind === 'added' ? '+' : file.kind === 'removed' ? '−' : '~'}</span>
        <PixelIcon name='document' size={15} />
        <span className='history-change-name'>{file.name}</span>
      </button>
    </li>
  );
}

function Directory({ directory, openPaths, setOpenPaths, selectedFilePath, onSelectFile, onShowDiff }) {
  const open = openPaths.has(directory.path);
  const files = descendants(directory);
  const directories = Array.from(directory.directories.values()).sort((a, b) => a.name.localeCompare(b.name));
  const directFiles = [...directory.files].sort((a, b) => a.name.localeCompare(b.name));

  function toggle() {
    setOpenPaths(previous => {
      const next = new Set(previous);
      if (next.has(directory.path)) next.delete(directory.path);
      else next.add(directory.path);
      return next;
    });
  }

  return (
    <li className='history-change-directory'>
      <div className='history-change-directory-row'>
        <button type='button' className='history-change-directory-toggle' aria-expanded={open} onClick={toggle}>
          <PixelIcon name={open ? 'folder' : 'folder'} size={16} />
          <span className='history-change-name'>{directory.name}</span>
          <Counts files={files} />
          <PixelIcon name='next' size={13} className={`history-tree-chevron${open ? ' is-open' : ''}`} />
        </button>
        <button type='button' className='history-folder-diff' onClick={() => onShowDiff(directory.path)}>Diff</button>
      </div>
      {open && (
        <ul className='history-change-children'>
          {directories.map(child => (
            <Directory key={child.path} directory={child} openPaths={openPaths} setOpenPaths={setOpenPaths}
              selectedFilePath={selectedFilePath} onSelectFile={onSelectFile} onShowDiff={onShowDiff} />
          ))}
          {directFiles.map(file => (
            <FileRow key={file.path} file={file} selected={selectedFilePath === file.path} onSelect={onSelectFile} />
          ))}
        </ul>
      )}
    </li>
  );
}

export default function HistoryChangeTree({ files = [], commitCID, selectedFilePath, onSelectFile, onShowDiff }) {
  const tree = useMemo(() => createTree(files), [files]);
  const [openPaths, setOpenPaths] = useState(new Set());
  const directories = Array.from(tree.directories.values()).sort((a, b) => a.name.localeCompare(b.name));
  const rootFiles = [...tree.files].sort((a, b) => a.name.localeCompare(b.name));

  useEffect(() => {
    setOpenPaths(new Set(directories.map(directory => directory.path)));
  }, [commitCID, files.length]);

  if (!files.length) return <p className='history-no-changes'>No files changed in this commit.</p>;
  return (
    <ul className='history-change-tree' aria-label='Files changed in this commit'>
      {directories.map(directory => (
        <Directory key={directory.path} directory={directory} openPaths={openPaths} setOpenPaths={setOpenPaths}
          selectedFilePath={selectedFilePath} onSelectFile={onSelectFile} onShowDiff={onShowDiff} />
      ))}
      {rootFiles.map(file => (
        <FileRow key={file.path} file={file} selected={selectedFilePath === file.path} onSelect={onSelectFile} />
      ))}
    </ul>
  );
}

export { changeKind };
