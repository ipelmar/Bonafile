import React, { useEffect, useState } from 'react';
import PixelDialog from './PixelDialog';
import { PixelButton } from './PixelUI';
import PixelIcon from './PixelIcon';
import AddressAvatar from './AddressAvatar';
import { formatAddress } from '../utils/formatAddress';
import UnifiedDiff from './UnifiedDiff';
import HistoryChangeTree, { changeKind } from './HistoryChangeTree';

function shortCID(cid) {
  const value = String(cid || '');
  return value.length > 24 ? `${value.slice(0, 12)}…${value.slice(-8)}` : value;
}

function statusLabel(kind) {
  return kind === 'added' ? 'Added' : kind === 'removed' ? 'Removed' : 'Changed';
}

function StatusBadge({ kind }) {
  return <span className={`history-diff-status is-${kind}`}>{statusLabel(kind)}</span>;
}

export default function ProjectHistoryDialog({
  open,
  onClose,
  changes = [],
  reviewWorkflow,
  onPreview,
  onVoteRemoval,
  onAcceptRemoval,
  onOpenAuthor,
  onDownload,
  onDiff,
}) {
  const commitChanges = Array.isArray(changes) ? changes : [];
  const latestCID = commitChanges.at(-1)?.cid || '';
  const [selectedCID, setSelectedCID] = useState('');
  const [selectedFilePath, setSelectedFilePath] = useState('');
  const [folderSummaryPath, setFolderSummaryPath] = useState('');
  const [diffFiles, setDiffFiles] = useState([]);
  const [diffLoading, setDiffLoading] = useState(false);
  const [diffError, setDiffError] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (open) {
      setSelectedCID(latestCID);
      setSelectedFilePath('');
      setFolderSummaryPath('');
      setDiffFiles([]);
      setDiffError('');
      setError('');
    } else {
      setSelectedCID('');
      setSelectedFilePath('');
      setFolderSummaryPath('');
      setDiffFiles([]);
      setDiffError('');
      setError('');
    }
  }, [open, latestCID]);

  const selectedIndex = commitChanges.findIndex(change => change.cid === selectedCID);
  const selectedCommit = selectedIndex >= 0 ? commitChanges[selectedIndex] : null;
  const changedFiles = diffFiles.map(file => ({ ...file, kind: changeKind(file) }));
  const selectedFile = changedFiles.find(file => file.path === selectedFilePath);
  const folderFiles = folderSummaryPath
    ? changedFiles.filter(file => file.path.startsWith(`${folderSummaryPath}/`))
    : [];

  useEffect(() => {
    if (!open || !selectedCID || !onDiff || selectedIndex < 0) {
      setDiffFiles([]);
      setDiffError('');
      setDiffLoading(false);
      return undefined;
    }
    let active = true;
    setDiffFiles([]);
    setDiffError('');
    setDiffLoading(true);
    onDiff(selectedIndex)
      .then(files => { if (active) setDiffFiles(Array.isArray(files) ? files : []); })
      .catch(error => { if (active) setDiffError(error.reason || error.message || 'Could not load this commit diff.'); })
      .finally(() => { if (active) setDiffLoading(false); });
    return () => { active = false; };
  }, [open, selectedCID, selectedIndex, onDiff]);

  if (!open) return null;

  async function run(action) {
    setBusy(true);
    setError('');
    try {
      await action();
    } catch (actionError) {
      setError(actionError.reason || actionError.message || 'The action failed.');
    } finally {
      setBusy(false);
    }
  }

  async function download() {
    if (busy || !onDownload) return;
    setBusy(true);
    setError('');
    try {
      await onDownload();
      onClose();
    } catch (actionError) {
      setError(actionError.reason || actionError.message || 'Could not download the project.');
    } finally {
      setBusy(false);
    }
  }

  function selectCommit(change) {
    setSelectedCID(change.cid);
    setSelectedFilePath('');
    setFolderSummaryPath('');
  }

  function selectFile(file) {
    setSelectedFilePath(file.path);
    setFolderSummaryPath('');
  }

  function showFolderDiff(path) {
    setFolderSummaryPath(path);
    setSelectedFilePath('');
  }

  const votePercent = Number(selectedCommit?.votesToRemove) || 0;

  return (
    <PixelDialog title='History' onClose={onClose} className='project-history-dialog'>
      <div className='project-history-content'>
        <div className='project-history-layout'>
          <aside className='history-commit-sidebar' aria-label='Project commits'>
            <header className='history-sidebar-heading'>
              <span>Commits</span>
              <small>{commitChanges.length}</small>
            </header>
            {commitChanges.length === 0 ? (
              <p className='history-empty-state'>No commits yet.</p>
            ) : (
              <ol className='history-commit-list'>
                {commitChanges.map((change, index) => {
                  const selected = selectedCID === change.cid;
                  const head = index === commitChanges.length - 1;
                  return (
                    <li key={change.cid} className={`history-commit-item${selected ? ' is-selected' : ''}`}>
                      <button type='button' className='history-commit-select' aria-pressed={selected}
                        onClick={() => selectCommit(change)}>
                        <PixelIcon name='commit' size={17} />
                        <span className='history-commit-title' title={change.title || change.cid}>{change.title || 'Untitled commit'}</span>
                        {head && <span className='history-head-badge'>HEAD</span>}
                      </button>
                      <button type='button' className='history-commit-cid' disabled={!onPreview}
                        onClick={() => onPreview?.(change.cid)} title={`Preview commit ${change.cid}`}
                        aria-label={`Preview commit ${change.cid}`}>
                        {shortCID(change.cid)} <PixelIcon name='next' size={12} />
                      </button>
                    </li>
                  );
                })}
              </ol>
            )}
          </aside>

          <section className='history-commit-inspector' aria-label='Selected commit details'>
            {selectedCommit ? (
              <>
                <header className='history-inspector-header'>
                  <div className='history-inspector-title'>
                    <span className='history-inspector-kicker'>{selectedCommit.source ? 'Merge commit' : 'Commit'} · {shortCID(selectedCommit.cid)}</span>
                    <h3>{selectedCommit.title || 'Untitled commit'}</h3>
                  </div>
                  {selectedCommit.changeMaker && (
                    <button type='button' className='history-author' disabled={!onOpenAuthor}
                      onClick={() => onOpenAuthor?.(selectedCommit.changeMaker)}>
                      <AddressAvatar address={selectedCommit.changeMaker} size={32} />
                      <span>{formatAddress(selectedCommit.changeMaker, 8, 5).replace('...', '…')}</span>
                    </button>
                  )}
                </header>

                <section className='history-commit-description'>
                  <h4>Description</h4>
                  <p>{selectedCommit.description?.trim() || 'No description provided.'}</p>
                </section>

                {!reviewWorkflow && (
                  <div className='history-removal-actions'>
                    <span><PixelIcon name='merge' size={15} /> {votePercent.toFixed(1)}% removal votes</span>
                    <div>
                      {onVoteRemoval && <PixelButton type='button' disabled={busy} onClick={() => run(() => onVoteRemoval(selectedCommit))}>
                        {selectedCommit.voted ? 'Remove vote' : 'Vote removal'}
                      </PixelButton>}
                      {onAcceptRemoval && votePercent > 50 && <PixelButton type='button' disabled={busy}
                        className='history-accept-action' onClick={() => run(() => onAcceptRemoval(selectedCommit))}>
                        Accept removal
                      </PixelButton>}
                    </div>
                  </div>
                )}

                <div className='history-change-workspace'>
                  <section className='history-change-panel' aria-label='Changed files'>
                    <header className='history-change-heading'>
                      <h4><PixelIcon name='folder' size={17} /> Changed files</h4>
                      <span>{changedFiles.length}</span>
                    </header>
                    {diffLoading ? <p className='history-diff-loading' role='status'>Loading commit diff…</p> : diffError ? (
                      <p className='history-diff-loading history-diff-error' role='alert'>{diffError}</p>
                    ) : (
                      <HistoryChangeTree files={changedFiles} commitCID={selectedCommit.cid}
                        selectedFilePath={selectedFilePath} onSelectFile={selectFile} onShowDiff={showFolderDiff} />
                    )}
                  </section>

                  <section className='history-diff-inspector' aria-label='Commit diff'>
                    {diffLoading ? <p className='history-diff-loading' role='status'>Loading diff…</p> : selectedFile ? (
                      <>
                        <header className='history-diff-inspector-heading'>
                          <div><PixelIcon name='document' size={17} /><strong title={selectedFile.path}>{selectedFile.path}</strong></div>
                          <StatusBadge kind={selectedFile.kind} />
                        </header>
                        <UnifiedDiff files={[selectedFile]} />
                      </>
                    ) : folderSummaryPath ? (
                      <>
                        <header className='history-diff-inspector-heading'>
                          <div><PixelIcon name='folder' size={17} /><strong title={folderSummaryPath}>{folderSummaryPath}</strong></div>
                          <span>{folderFiles.length} files</span>
                        </header>
                        <ul className='history-folder-file-list'>
                          {folderFiles.map(file => (
                            <li key={file.path}>
                              <button type='button' onClick={() => selectFile(file)}>
                                <StatusBadge kind={file.kind} /><span>{file.path.slice(folderSummaryPath.length + 1)}</span>
                              </button>
                            </li>
                          ))}
                        </ul>
                      </>
                    ) : (
                      <div className='history-diff-placeholder'>
                        <PixelIcon name='commit' size={22} />
                        <p>{changedFiles.length ? 'Choose a file to inspect its diff, or use a folder’s Diff button for a change summary.' : 'This commit has no file changes.'}</p>
                      </div>
                    )}
                  </section>
                </div>
              </>
            ) : (
              <div className='history-diff-placeholder'><p>Select a commit to view its details.</p></div>
            )}
          </section>
        </div>

        {error && <p className='history-action-error' role='alert'>{error}</p>}
        {onDownload && (
          <footer className='history-dialog-footer'>
            <PixelButton primary type='button' disabled={busy} onClick={download}>
              <PixelIcon name='folder' size={16} /> {busy ? 'Preparing ZIP…' : 'Download project ZIP'}
            </PixelButton>
          </footer>
        )}
      </div>
    </PixelDialog>
  );
}
