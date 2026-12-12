import React from 'react';

function lineClass(line) {
  if (line.startsWith('+') && !line.startsWith('+++')) return 'diff-added';
  if (line.startsWith('-') && !line.startsWith('---')) return 'diff-removed';
  if (line.startsWith('@') || line.startsWith('diff ') || line.startsWith('---') || line.startsWith('+++')) return 'diff-meta';
  return '';
}

export default function UnifiedDiff({ files = [] }) {
  if (files.length === 0) return <p className='diff-empty'>No line changes in this selection.</p>;
  return (
    <div className='history-diff-list'>
      {files.map(file => (
        <details key={file.path} open>
          <summary>{file.path}</summary>
          <pre>{file.diff.split('\n').slice(0, -1).map((line, row) => (
            <span key={`${row}-${line}`} className={lineClass(line)}>{line}{'\n'}</span>
          ))}</pre>
        </details>
      ))}
    </div>
  );
}
