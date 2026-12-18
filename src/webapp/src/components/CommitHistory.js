import { PixelPanel } from './PixelUI';
import React, { useEffect, useState } from 'react';
import { localAPI } from '../utils/localAPI';
import PixelDialog from './PixelDialog';
import PixelIcon from './PixelIcon';
import { useNavigate } from 'react-router-dom';

const shortCID = cid => {
  const value = String(cid || '');
  return value.length > 24 ? `${value.slice(0, 12)}…${value.slice(-8)}` : value || '—';
};

export default function CommitHistory({ name, contract, refreshKey = 0 }) {
  const navigate = useNavigate();
  const [commits, setCommits] = useState([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState(null);

  useEffect(() => {
    let active = true;
    async function load() {
      setError('');
      try {
        const cids = await contract.getChangesOrProposals(name, true);
        const history = await Promise.all(cids.map(async cid => {
          const [metadata, parents, author] = await Promise.all([
            localAPI('get_patch_info', { patch: cid }).catch(() => ({ info: {} })),
            typeof contract.getCommitParents === 'function'
              ? contract.getCommitParents(name, cid).catch(() => ['', ''])
              : Promise.resolve(['', '']),
            contract.getChangeMaker(name, cid).catch(() => ''),
          ]);
          return { cid, ...metadata.info, author, firstParent: parents[0], mergeParent: parents[1] };
        }));
        if (active) { setCommits(history.reverse()); setError(''); setLoading(false); }
      } catch (loadError) {
        if (active) { setError(loadError.reason || loadError.message); setLoading(false); }
      }
    }
    load();
    return () => { active = false; };
  }, [contract, name, refreshKey]);

  function previewCommit() {
    if (!selected) return;
    const url = `/project/${encodeURIComponent(name)}/commit/${encodeURIComponent(selected.cid)}`;
    setSelected(null);
    navigate(url);
  }

  return (
    <PixelPanel order={4} className='commit-history'>
      <div className='worktree-heading'>
        <h2><PixelIcon name='commit' size={23} /> Commit history</h2>
        <small className='commit-history-count'>{commits.length}</small>
      </div>
      {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
      {loading && <p role='status'>Loading commit history…</p>}
      {!loading && !error && commits.length === 0 && <p>No commits yet.</p>}
      <ol className={loading ? 'commit-graph' : 'commit-graph content-ready'} aria-label='Commit graph'>
        {commits.map((commit, index) => (
          <li className={`commit-graph-row${commit.mergeParent ? ' is-merge' : ''}${index === 0 ? ' is-head' : ''}`} key={commit.cid}>
            <svg className='commit-graph-lanes' viewBox='0 0 52 64' preserveAspectRatio='none' aria-hidden='true' focusable='false'>
              {index > 0 && <path className='commit-graph-trunk' d='M18 0 V25' />}
              {index < commits.length - 1 && <path className='commit-graph-trunk' d='M18 39 V64' />}
              {commit.mergeParent && <path className='commit-graph-branch' d='M18 32 C18 47 39 47 39 59' />}
              {commit.mergeParent && <circle className='commit-graph-branch-point' cx='39' cy='59' r='3.5' />}
              <circle className='commit-graph-point' cx='18' cy='32' r={index === 0 ? '6' : '4.5'} />
            </svg>
            <div className='commit-graph-entry'>
              <div className='commit-graph-title-row'>
                <button className='commit-hash-button' type='button' onClick={() => setSelected(commit)}
                  aria-label={`View commit ${shortCID(commit.cid)}`}>
                  {shortCID(commit.cid)}
                </button>
                {index === 0 && <span className='commit-graph-head'>HEAD</span>}
                {commit.mergeParent && <span className='commit-graph-merge'>MERGE</span>}
              </div>
              <small className='commit-graph-meta'>
                {commit.title || (index === 0 ? 'Branch head' : `Parent ${shortCID(commit.firstParent || commits[index - 1].cid)}`)}
                {commit.mergeParent && <span className='commit-graph-merge-source'> · from {commit.source_branch || shortCID(commit.mergeParent)}</span>}
              </small>
            </div>
          </li>
        ))}
      </ol>
      {selected && (
        <PixelDialog title='Commit details' onClose={() => setSelected(null)} className='commit-detail-dialog'
          portal closeOnLeft backdropClassName='commit-detail-backdrop'>
          <div className='commit-detail-content'>
            <div className='commit-detail-summary'>
              <span className='commit-detail-kicker'>{selected.mergeParent ? 'Merge commit' : 'Commit'}</span>
              <h3>{selected.title || 'Untitled commit'}</h3>
            </div>
            <section className='commit-detail-description' aria-labelledby='commit-description-heading'>
              <h4 id='commit-description-heading'>Description</h4>
              <p>{selected.description?.trim() || 'No description provided.'}</p>
            </section>
            <dl className='commit-detail-facts'>
              {selected.author && <div><dt>Author</dt><dd><code>{selected.author}</code></dd></div>}
              {selected.firstParent && <div><dt>Parent</dt><dd><code>{selected.firstParent}</code></dd></div>}
              {selected.mergeParent && <div><dt>{selected.source_branch ? `Merge from ${selected.source_branch}` : 'Merge parent'}</dt><dd><code>{selected.mergeParent}</code></dd></div>}
              {selected.source_hash && <div><dt>Source branch head</dt><dd><code>{selected.source_hash}</code></dd></div>}
              {selected.target_hash && <div><dt>Target branch head</dt><dd><code>{selected.target_hash}</code></dd></div>}
            </dl>
            <button type='button' className='commit-detail-preview' onClick={previewCommit}
              aria-label={`Preview commit ${selected.cid}`} title='Open this commit in the project view'>
              <span className='commit-detail-preview-icon'><PixelIcon name='project' size={20} /></span>
              <span className='commit-detail-preview-copy'><small>PREVIEW COMMIT</small><code>{selected.cid}</code></span>
              <PixelIcon name='next' size={20} />
            </button>
          </div>
        </PixelDialog>
      )}
    </PixelPanel>
  );
}
