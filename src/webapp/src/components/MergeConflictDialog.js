import React, { useEffect, useState } from 'react';
import PixelDialog from './PixelDialog';
import { PixelButton } from './PixelUI';
import { localAPIBase } from '../utils/apiBase';
import { privateHeaders, privateLabel } from '../utils/privateProjects';
import '../css/merge-conflicts.css';

async function loadVersion(path, history, project, signal) {
  const query = new URLSearchParams({ file_name: path });
  history.forEach(cid => query.append('change', cid));
  const response = await fetch(`${localAPIBase()}/api/file_preview?${query}`, { headers: privateHeaders(project), signal });
  if (response.status === 404) return { message: 'Absent in this revision' };
  if (!response.ok) throw new Error('Preview unavailable');
  const type = response.headers.get('content-type') || '';
  if (!/^(text\/|application\/(json|xml|javascript))/.test(type)) return { message: 'No text preview' };
  return { text: await response.text() };
}

function VersionPanel({ side, history, path, project, branch, editable, choice, choose }) {
  const [version, setVersion] = useState(null);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setVersion(null);
    loadVersion(path, history, project, controller.signal)
      .then(data => { if (!controller.signal.aborted) setVersion(data); })
      .catch(() => { if (!controller.signal.aborted) setVersion({ error: true }); });
    return () => controller.abort();
  }, [path, history, project, attempt]);
  return <section className="merge-version">
    <header><small>{side}</small><strong>{branch}</strong></header>
    <pre tabIndex={0}>{version?.text ?? version?.message ?? (version?.error ? 'Preview unavailable' : 'Loading…')}</pre>
    {version?.error && <PixelButton type="button" onClick={() => retry(attempt + 1)}>Retry preview</PixelButton>}
    {side !== 'Base' && <footer>
      <PixelButton type="button" aria-pressed={choice === side.toLowerCase()} onClick={() => choose(side.toLowerCase())}>Use {side.toLowerCase()}</PixelButton>
      {editable && version?.text !== undefined && <PixelButton type="button" onClick={() => choose('edit', version.text)}>Edit from {side.toLowerCase()}</PixelButton>}
    </footer>}
  </section>;
}

export default function MergeConflictDialog({ resolution, setResolution, projectName, onClose, onSubmit, busy, error }) {
  const { paths, choices, edits, editable, versions } = resolution;
  const [selected, select] = useState(paths[0]);
  const path = paths.includes(selected) ? selected : paths[0];
  const choice = Object.hasOwn(choices, path) ? choices[path] : '';
  const remaining = paths.filter(name => !Object.hasOwn(choices, name)).length;
  function choose(action, text) {
    setResolution(prev => {
      const drafts = { ...prev.edits, [path]: text };
      if (action !== 'edit') delete drafts[path];
      return { ...prev, choices: { ...prev.choices, [path]: action }, edits: drafts };
    });
  }
  function panel(side) {
    return <VersionPanel key={path + side} side={side} path={path} history={versions[side]} project={projectName}
      branch={side === 'Base' ? 'Common ancestor' : privateLabel(resolution[side.toLowerCase()])}
      editable={editable.includes(path)} choice={choice} choose={choose} />;
  }
  return <PixelDialog portal title="Resolve merge conflicts" className="merge-resolver" onClose={onClose}>
    <form onSubmit={onSubmit}>
      <fieldset disabled={busy}>
        <label>Conflicting file
          <select value={path} onChange={event => select(event.target.value)}>
            {paths.map(name => <option key={name} value={name}>{Object.hasOwn(choices, name) ? '✓ ' : ''}{name}</option>)}
          </select>
        </label>
        <div className="merge-sides">{panel('Target')}{panel('Source')}</div>
        <details key={path}><summary>Common ancestor</summary>{panel('Base')}</details>
        {choice === 'edit' && <label>Merged result
          <textarea spellCheck={false} value={edits[path]} onChange={event => choose('edit', event.target.value)} />
        </label>}
        <div className="merge-decisions">
          {editable.includes(path) && choice !== 'edit' && <PixelButton type="button" onClick={() => choose('edit', '')}>Write result</PixelButton>}
          <PixelButton type="button" aria-pressed={choice === 'delete'} onClick={() => choose('delete')}>Delete path</PixelButton>
          <span role="status">{({ edit: 'Using edited result', delete: 'Path will be deleted', source: 'Using source', target: 'Using target' })[choice] || 'Choose a resolution'}</span>
        </div>
        {error && <p role="alert">{error}</p>}
        <footer className="merge-decisions"><span>{paths.length - remaining} of {paths.length} resolved</span>
          <PixelButton primary type="submit" disabled={busy || remaining > 0}>{busy ? 'Submitting…' : 'Request review'}</PixelButton>
        </footer>
      </fieldset>
    </form>
  </PixelDialog>;
}
