import React, { useState } from 'react';
import { localAPIBase } from '../utils/apiBase';
import { privateHeaders } from '../utils/privateProjects';

export default function MergeFileVersions({ path, versions, projectName }) {
  const [view, setView] = useState(null);
  async function read(side) {
    const request = { side, text: 'Loading…' };
    setView(request);
    let text;
    try {
      const query = new URLSearchParams({ file_name: path });
      versions[side].forEach(cid => query.append('change', cid));
      const response = await fetch(`${localAPIBase()}/api/file_preview?${query}`, { headers: privateHeaders(projectName) });
      if (response.status === 404) text = 'Path absent in this revision.';
      else if (!response.ok) throw new Error('Could not load this version.');
      else if (!/^(text\/|application\/(json|xml|javascript))/.test(response.headers.get('content-type') || '')) text = 'Binary file.';
      else text = await response.text();
    } catch (error) { text = error.message; }
    setView(current => current === request ? { side, text } : current);
  }
  return <div>
    {Object.keys(versions).map(side => <button type="button" key={side} className="pixel-button"
      aria-pressed={view?.side === side} onClick={() => read(side)}>{side}</button>)}
    {view && <pre style={{ maxHeight: '14rem', overflow: 'auto' }}>{view.text}</pre>}
  </div>;
}
