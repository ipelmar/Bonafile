import { isPrivateProject, privateHeaders, privateLabel, repositoryID } from '../utils/privateProjects';
import { localAPI } from '../utils/localAPI';
import { localAPIBase } from '../utils/apiBase';
import React, { useCallback, useEffect, useRef, useState } from 'react';
import { useLocation, useParams } from 'react-router-dom'
import { useWallet } from '../utils/WalletContext';
import { motion, useReducedMotion } from 'framer-motion';
import HomeSvg from '../assets/home.svg';
import { useNavigate } from 'react-router-dom';
import CodeEditor from '../components/CodeEditor';
import ProjectReadme, { rootReadme, revisionFileURL } from '../components/ProjectReadme';
import ProjectFiles from '../components/ProjectFiles';
import ProjectOverview from '../components/ProjectOverview';
import ProjectAvailability from '../components/ProjectAvailability';
import LocalVersionPanel from '../components/LocalVersionPanel';
import PixelIcon from '../components/PixelIcon';
import { EntranceBox, pixelMotion } from '../components/PixelUI';
import RepositoryBranches from '../components/RepositoryBranches';
import ProjectHistoryDialog from '../components/ProjectHistoryDialog';
import PixelDialog from '../components/PixelDialog';
import AddressAvatar from '../components/AddressAvatar';
import { PrivateProjectLock } from '../components/PrivateProjectGate';
import HelpButton from '../components/HelpButton';
import IPFSLoadingState from '../components/IPFSLoadingState';
import { formatAddress } from '../utils/formatAddress';
import { DOWNLOAD_URL_REVOKE_DELAY_MS } from '../utils/constants';


function readmeDescription(markdown) {
  if (typeof markdown !== 'string') return '';
  const paragraphs = markdown.replace(/\r/g, '').split(/\n\s*\n/);
  const intro = paragraphs.find(paragraph => {
    const lines = paragraph.split('\n').map(line => line.trim());
    return lines.some(line => line && !line.startsWith('#') && !line.startsWith('![') && !line.startsWith('[![') && !line.startsWith('<!--'));
  });
  if (!intro) return '';
  const text = intro.split('\n')
    .map(line => line.trim())
    .filter(line => line && !line.startsWith('#') && !line.startsWith('![') && !line.startsWith('[![') && !line.startsWith('<!--'))
    .join(' ')
    .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
    .replace(/[`*_~]/g, '')
    .trim();
  return text.length > 220 ? `${text.slice(0, 217).trimEnd()}…` : text;
}

const ProjectPage = () => {
  const reduceMotion = useReducedMotion();
    const { contract, account } = useWallet();
    const reviewWorkflow = typeof contract?.getReview === 'function';
    const navigate = useNavigate()
    const [project, setProject] = useState({changes: [], repositoryHistory: [], repositoryChanges: [], repositoryHead: '', localStatus: null, projectName: "", state: -1, files: [], directories: [], path: ''});
    const [projectTeam, setProjectTeam] = useState({ description: '', participants: [], maintainer: '' });
    const { projectName, proposalCID, commitCID } = useParams();
    const [ipfsHistory, setIPFSHistory] = useState(null);
    const location = useLocation();
    const [fileContent, setFileContent] = useState({content: false, fileName: ""})
    const [fileLoad, setFileLoad] = useState({ loading: false, error: '', name: '' });
    const [imageLoading, setImageLoading] = useState(false);
    const [imageError, setImageError] = useState('');
    const previewObjectURL = useRef('');
    const [fileBlame, setFileBlame] = useState(null)
    const [blameLoading, setBlameLoading] = useState(false)
    const [blameError, setBlameError] = useState('')
    const [isModalOpen, setModalOpen] = useState(false);
    const [loading, setLoading] = useState(true);
    const [loadError, setLoadError] = useState('');


    const openModal = () => {
      setModalOpen(true);
    };

    const closeModal = () => {
      setModalOpen(false);
    };

    const getChangeProcess = useCallback(async (changeCID, authorBranch = projectName, originalCID = changeCID) => {
      const [changeMaker, isVoted, rawVotesToRemove, rawTotalTokens, metadata] = await Promise.all([
        contract.getChangeMaker(authorBranch, originalCID),
        contract.isVoted(account, changeCID, false, projectName),
        contract.getChangeVotes(changeCID, false, projectName),
        contract.getTotalTokens(projectName),
        localAPI('get_patch_info', { patch: changeCID }).catch(() => ({ info: {} })),
      ]);
      let votesToRemove = rawVotesToRemove;
      let totalTokens = rawTotalTokens;
      votesToRemove = Number(votesToRemove);
      totalTokens = Number(totalTokens);

      const votesToRemovePercentage = parseFloat(100*(votesToRemove/totalTokens)).toString()
      return { ...metadata.info, cid: changeCID, changeMaker, votesToRemove: votesToRemovePercentage, voted: isVoted }
    }, [account, contract, projectName]);


    const getProjectDetails = useCallback(async () => {
      setLoading(true)
      setLoadError('')
      const accepted = await contract.getChangesOrProposals(projectName, true);
      let visibleAccepted = accepted;
      if (commitCID) {
        const selectedIndex = accepted.indexOf(commitCID);
        if (selectedIndex < 0) throw new Error('This commit is not part of the project’s accepted history.');
        visibleAccepted = accepted.slice(0, selectedIndex + 1);
      }
      setIPFSHistory({ projectName, changes: visibleAccepted });
      let participants = [];
      let maintainer = '';
      try {
        const addresses = await contract.getParticipants(projectName);
        maintainer = addresses[0] || '';
        if (projectName.includes('@') && typeof contract.branchMaintainer === 'function') {
          const branchMaintainer = await contract.branchMaintainer(projectName);
          if (branchMaintainer && !/^0x0{40}$/i.test(branchMaintainer)) maintainer = branchMaintainer;
        }
        participants = await Promise.all(addresses.map(async address => {
          let balance;
          try {
            const value = await contract.getBalance(address, projectName);
            balance = value.toString();
          } catch (_) { /* Older contract versions may not expose token balances. */ }
          return { address, balance };
        }));
      } catch (error) {
        console.error('Could not load project contributors:', error);
      }
      setProjectTeam(previous => ({ ...previous, participants, maintainer }));
      const acceptedObjects = await Promise.all(accepted.map(cid => getChangeProcess(cid)));
      const visibleAcceptedObjects = commitCID
        ? acceptedObjects.slice(0, visibleAccepted.length)
        : acceptedObjects;
      let changes = visibleAccepted;
      let objectsList = visibleAcceptedObjects;
      let rebasePreview = false;
      if (proposalCID) {
        const plan = typeof contract.getRebase === 'function'
          ? await contract.getRebase(projectName, proposalCID) : null;
        if (plan?.replacement?.length) {
          rebasePreview = true;
          changes = Array.from(plan.replacement);
          const { source } = await contract.getReview(projectName, proposalCID, account);
          const common = plan.original.findIndex((cid, i) => changes[i] !== cid);
          const start = common < 0 ? plan.original.length : common;
          const baseLength = changes.length - (plan.original.length - start);
          objectsList = await Promise.all(changes.map((cid, i) => {
            if (i < start) return getChangeProcess(cid);
            if (i < baseLength) return getChangeProcess(cid, source);
            return getChangeProcess(cid, projectName, plan.original[start + i - baseLength]);
          }));
        } else {
          changes = [...accepted, proposalCID];
          objectsList = [...acceptedObjects, await getChangeProcess(proposalCID)];
        }
      }
      let currentProjectState = {
        state: -1,
        projectName,
        changes: objectsList,
        rebasePreview,
        repositoryHistory: rebasePreview ? objectsList : visibleAcceptedObjects,
        repositoryChanges: visibleAccepted,
        repositoryHead: visibleAccepted.at(-1) || '',
        localStatus: null,
        files: [],
        directories: [],
        path: '',
      };

      try {
        const data = await localAPI('check-project', { "name": currentProjectState.projectName, "changes": currentProjectState.changes });

        if (data["message"] === 353) {
          currentProjectState = {...currentProjectState, state: 353}
        } else if (data["message"] === 354) {
          currentProjectState = {...currentProjectState, state: 354}
        } else if (data["message"] === 351) {
          currentProjectState = {...currentProjectState, state: 351}
        }

        try {

          const data = await localAPI('get_project_files', { "changes": changes, 'name': currentProjectState.projectName });
          currentProjectState = {...currentProjectState, files: Array.isArray(data.files) ? data.files : [], directories: Array.isArray(data.directories) ? data.directories : []};
          const readme = rootReadme(currentProjectState.files, currentProjectState.directories);
          let description = '';
          if (readme) {
            try {
              const response = await fetch(revisionFileURL(readme, changes), { headers: privateHeaders(projectName) });
              if (!response.ok) throw new Error('README unavailable');
              const text = await response.text();
              currentProjectState.readme = { name: readme, text, changes };
              description = readmeDescription(text);
            } catch {
              currentProjectState.readme = { name: readme, error: true };
            }
          }
          setProjectTeam(previous => ({ ...previous, description }));
          if (currentProjectState.state !== 353) {
            try {
              const { status } = await localAPI('worktree_status', { name: projectName });
              currentProjectState.localStatus = status || null;
              if (!proposalCID && !commitCID) currentProjectState.unstaged = status?.unstaged || [];
            } catch (error) {
              console.info('Local checkout version is unavailable:', error);
            }
          }

        } catch (error) {
            console.error('Error uploading file:', error);
            setLoadError(error.message || 'Could not retrieve project files.');
        }

      } catch (error) {
          console.error("Can't get project details", error);
          setLoadError(error.message || 'Could not retrieve project data.');
      }
      setProject(currentProjectState)
      setLoading(false)

  }, [account, commitCID, contract, getChangeProcess, projectName, proposalCID]);

  const downloadProject = async () => {
    const response = await fetch(`${localAPIBase()}/api/download_project_archive`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...privateHeaders(projectName) },
      body: JSON.stringify({ changes: project.changes.map(change => change.cid), file_name: project.projectName }),
    });
    if (!response.ok) {
      const result = await response.json().catch(() => ({}));
      throw new Error(result.error || 'Could not prepare the project archive.');
    }
    const archive = await response.blob();
    const downloadURL = URL.createObjectURL(archive);
    const link = document.createElement('a');
    const safeName = project.projectName.replace(/[\\/:*?"<>|\u0000-\u001f]/g, '_') || 'bonafile-project';
    link.href = downloadURL;
    link.download = `${safeName}.zip`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(downloadURL), DOWNLOAD_URL_REVOKE_DELAY_MS);
  }

  const loadBlame = async () => {
    setBlameLoading(true);
    setBlameError('');
    try {
      const data = await localAPI('history_blame', {
        changes: project.changes.map(change => change.cid), file_name: fileContent.fileName,
      });
      const authors = Object.fromEntries(project.changes.map(change => [change.cid, {
        address: change.changeMaker || '', title: change.title || change.cid,
      }]));
      setFileBlame({ lines: data.lines || [], authors });
    } catch (error) {
      setBlameError(error.message || 'Could not load line history.');
    } finally {
      setBlameLoading(false);
    }
  }

  const loadCommitDiff = useCallback(async index => {
    const data = await localAPI('history_diff', {
      changes: (project.repositoryHistory || project.changes).map(change => change.cid), index,
    });
    return data.files || [];
  }, [project.repositoryHistory, project.changes]);

  const getFileContent = async(file_name) => {
    setFileLoad({ loading: true, error: '', name: file_name });
    setFileContent({ content: null, fileName: file_name });
    setImageLoading(false);
    setImageError('');
    if (previewObjectURL.current) {
      URL.revokeObjectURL(previewObjectURL.current);
      previewObjectURL.current = '';
    }
    try {
      setFileBlame(null);
      setBlameError('');

      const query = new URLSearchParams({ file_name });
      project.changes.forEach(change => query.append('change', change.cid));
      const response = await fetch(`${localAPIBase()}/api/file_preview?${query.toString()}`, { headers: privateHeaders(projectName) });
      if (!response.ok) {
        let message = `Could not retrieve this file (HTTP ${response.status}).`;
        try { message = (await response.json()).error || message; } catch (_) { /* Keep the fallback. */ }
        throw new Error(message);
      }
      const contentType = (response.headers.get('content-type') || '').split(';')[0].toLowerCase();
      if (contentType.startsWith('text/') || /^(application\/(json|xml|javascript|x-sh|toml|yaml))$/.test(contentType)) {
        setFileContent({ content: await response.text(), fileName: file_name });
      } else {
        const objectURL = URL.createObjectURL(await response.blob());
        previewObjectURL.current = objectURL;
        setFileContent({ content: { url: objectURL, contentType }, fileName: file_name });
        setImageLoading(contentType.startsWith('image/'));
      }
      setFileLoad({ loading: false, error: '', name: file_name });
    } catch (error) {
        console.error('Error uploading file:', error);
        setFileLoad({ loading: false, error: error.message || 'Could not retrieve this file.', name: file_name });
    }
  }

  const shortCID = cid => cid && cid.length > 24 ? `${cid.slice(0, 10)}…${cid.slice(-6)}` : (cid || 'No commits');

  useEffect(() => {
      getProjectDetails().catch(error => {
        console.error('Could not load project:', error);
        setLoadError(error.message || 'Could not retrieve project data.');
        setLoading(false);
      });
  }, [getProjectDetails]);

  useEffect(() => () => {
    if (previewObjectURL.current) URL.revokeObjectURL(previewObjectURL.current);
  }, []);


  const getClassFoldersOrText = () => {
    return project.files.length > 0 ? 'projectListProposals' : 'projectListProposals ListOfPatchesNo';
  }

  const closeFile = () => {
    if (previewObjectURL.current) {
      URL.revokeObjectURL(previewObjectURL.current);
      previewObjectURL.current = '';
    }
    setFileContent({ content: false, fileName: '' });
    setFileBlame(null);
    setFileLoad({ loading: false, error: '', name: '' });
    setImageLoading(false);
    setImageError('');
    setBlameError('');
  };

  const previewCommit = cid => {
    navigate(`/project/${encodeURIComponent(projectName)}/commit/${encodeURIComponent(cid)}`);
  }

  const voteToChangeRemoval = async change => {
    if (!change.voted) {
      const transaction = await contract.voteForChangeProposal(change.cid, false, projectName);
      await transaction.wait()
    } else {
      const transaction = await contract.removeVote(change.cid, false, projectName);
      await transaction.wait()
    }
    await getProjectDetails();
  }

  const acceptChangeRemoval = async change => {
    const transaction = await contract.acceptRemoval(change.cid, projectName);
    await transaction.wait();
    let localError;
    try {
      await localAPI('accept_remove', { name: projectName, patch: change.cid });
    } catch (error) {
      localError = error;
    }
    await getProjectDetails();
    if (localError) throw new Error(`Accepted on-chain, but the local checkout could not update: ${localError.message}`);
  }

    return (
    <div className='background project-background'>
        <ProjectHistoryDialog
          open={isModalOpen}
          onClose={closeModal}
          changes={project.repositoryHistory || project.changes}
          reviewWorkflow={reviewWorkflow}
          onPreview={project.rebasePreview ? null : previewCommit}
          onVoteRemoval={voteToChangeRemoval}
          onAcceptRemoval={acceptChangeRemoval}
          onOpenAuthor={address => navigate(`/${address}`)}
          onDownload={downloadProject}
          onDiff={loadCommitDiff}
        />

        {fileContent.content !== false && (
          <PixelDialog title={fileContent.fileName} onClose={closeFile} className='project-file-dialog'
            headerActions={typeof fileContent.content === 'string' && !fileLoad.loading && !fileLoad.error && (
                <button type='button' className='pixel-button file-dialog-blame-button' onClick={() => fileBlame ? setFileBlame(null) : loadBlame()} disabled={blameLoading}>
                  {blameLoading ? 'Loading…' : fileBlame ? 'Code' : 'Blame'}
                </button>
              )}>
            <div className='project-file-dialog-body'>
              {fileLoad.loading ? <IPFSLoadingState /> : fileLoad.error ? (
                <IPFSLoadingState error={fileLoad.error} onRetry={() => getFileContent(fileLoad.name)} />
              ) : blameError ? (
                <div className='project-file-message' role='alert'>{blameError}</div>
              ) : fileBlame ? (
                <div className='file-blame' aria-label={`Line authors for ${fileContent.fileName}`}>
                  {fileBlame.lines.map(line => {
                    const credit = fileBlame.authors[line.cid] || { address: '', title: line.cid };
                    const author = credit.address || 'Unknown author';
                    return (
                      <div className='file-blame-line' key={`${line.number}-${line.cid}`}>
                        <span className='file-blame-number'>{line.number}</span>
                        <div className='file-blame-origin'>
                          {author !== 'Unknown author' && <AddressAvatar address={author} size={24} />}
                          <span className='file-blame-credit'>
                            <button type='button' className='file-blame-author' title={author} onClick={() => author !== 'Unknown author' && navigate(`/${author}`)}>
                              {author === 'Unknown author' ? author : formatAddress(author, 6, 4).replace('...', '…')}
                            </button>
                            <small className='file-blame-commit' title={`${credit.title} · ${line.cid}`}>{credit.title || line.cid}</small>
                          </span>
                        </div>
                        <pre><code>{line.text || ' '}</code></pre>
                      </div>
                    );
                  })}
                </div>
              ) : typeof fileContent.content === 'string' ? (
                <CodeEditor code={fileContent.content} filename={fileContent.fileName} />
              ) : fileContent.content?.contentType?.startsWith('image/') ? (
                <div className='project-file-image'>
                  {imageLoading && <IPFSLoadingState />}
                  {imageError ? <div className='project-file-message' role='alert'>{imageError}</div> : (
                    <img src={fileContent.content.url} alt={fileContent.fileName}
                      onLoad={() => setImageLoading(false)}
                      onError={() => { setImageLoading(false); setImageError('Could not display this image.'); }} />
                  )}
                </div>
              ) : fileContent.content?.url ? (
                <div className='project-file-message'>
                  <p>Preview is unavailable for this file type.</p>
                  <a href={fileContent.content.url} download={fileContent.fileName}>Download {fileContent.fileName}</a>
                </div>
              ) : null}
            </div>
          </PixelDialog>
        )}

        <div className='lineProjectPage project-workspace'>
        <div className='onSideProjectPage'>
        <div className='projectHeaderLineProposals'>
          <motion.button type='button' whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} onClick={() => {navigate('/')}} className='projectHeader HomeButtonDiv'>
              <img className="HomeButton" src={HomeSvg} alt="" />
          </motion.button>

          <div className='projectHeader'>
            {project.projectName !== "" && <h1 className='CIDtextHeader'>{privateLabel(project.projectName)}{isPrivateProject(projectName) && <small> · Private</small>}</h1>}
            {project.projectName === "" && <h1>Loading project</h1>}
          </div>

          <motion.button type='button' onClick={openModal} whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion}
            className='projectHeader changesButton project-history-head'
            aria-label={`Open history at ${commitCID ? 'commit' : 'repository HEAD'} ${project.repositoryHead || 'unavailable'}`} title={project.repositoryHead || 'Repository history'}>
            <h1><PixelIcon name='commit' size={18} /> History</h1>
            <span className='project-head-inline'><small>{commitCID ? 'AT' : 'HEAD'}</small>{project.state === -1
              ? <span className='project-head-loading' role='status'><span className='project-head-spinner' />Loading HEAD</span>
              : <code>{shortCID(project.repositoryHead)}</code>}</span>
          </motion.button>

          <motion.button type='button' onClick={() => navigate(`/project/${encodeURIComponent(projectName)}/development`)} whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} className='projectHeader toTheEnd changesButton'>
            <h1><PixelIcon name='branch' size={18} /> Development</h1>
          </motion.button>

          <motion.button type='button' aria-label='Open wallet profile' onClick={() => navigate(`/${account}`)} whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} className='projectHeader accountButton toTheEnd'>
            <div className='accountLogo'>
              <AddressAvatar address={account} size={36} />
            </div>
          </motion.button>
          <PrivateProjectLock />
          <HelpButton className='projectHeader' />

        </div>

        {location.state?.seedingWarning && (
          <p role='alert' className='worktree-unstaged'>
            Project created, but automatic local seeding failed: {location.state.seedingWarning}
          </p>
        )}

        <div className='project-content-layout'>
        <div className='project-tree-column'>
        <EntranceBox as="div" className={`${getClassFoldersOrText()} project-file-panel`}>
        {!loading ?
        loadError ? <IPFSLoadingState error={loadError} onRetry={() => getProjectDetails().catch(error => {
          setLoadError(error.message || 'Could not retrieve project data.');
          setLoading(false);
        })} /> :
        <motion.div className='project-files-enter'
          initial={reduceMotion ? false : { opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }}
          transition={reduceMotion ? { duration: 0 } : { duration: 0.44, ease: [0.25, 0.1, 0.25, 1] }}>
          <ProjectFiles
            files={project.files}
            directories={project.directories}
            currentPath={project.path}
            unstaged={project.unstaged}
            onOpenFolder={path => setProject(current => ({ ...current, path }))}
            onOpenFile={getFileContent}
          />
        </motion.div>

        : <IPFSLoadingState />} </EntranceBox>

        {!loading && !loadError && !project.path && project.readme && (
          <ProjectReadme readme={project.readme} files={project.files} projectName={projectName} onOpenFile={getFileContent} />
        )}
        </div>
        <aside className='project-sidebar' aria-busy={loading}>
        {project.rebasePreview && <div className='worktree-panel' role='status'>
          Rebase preview · {project.changes.length} revisions
        </div>}
        <ProjectOverview
          name={privateLabel(projectName)}
          description={projectTeam.description}
          participants={projectTeam.participants}
          maintainer={projectTeam.maintainer}
          changes={project.changes}
        />
        <RepositoryBranches key={`branches:${projectName}`} contract={contract} projectName={projectName} />
        <LocalVersionPanel
          loading={loading}
          projectName={projectName} allowClone={!proposalCID && !commitCID && !loadError} onClone={getProjectDetails}
          tracked={project.state !== -1 && project.state !== 353}
          repositoryChanges={project.repositoryChanges}
          status={project.localStatus}
        />
        <ProjectAvailability key={`availability:${projectName}`}
          history={[
            ...(ipfsHistory?.projectName === projectName ? ipfsHistory.changes : []),
            ...(isPrivateProject(projectName) ? [repositoryID(projectName).slice('private-'.length), projectName.split('@')[1]].filter(Boolean) : []),
          ]}
          onRepaired={() => getProjectDetails().catch(error => {
            setLoadError(error.message || 'Could not retrieve project data.');
            setLoading(false);
          })}
          cids={Array.from(new Set([
          ...(ipfsHistory?.projectName === projectName ? ipfsHistory.changes : []),
          ...(proposalCID ? [proposalCID] : []),
          ...(isPrivateProject(projectName) ? [repositoryID(projectName).slice('private-'.length), projectName.split('@')[1]].filter(Boolean) : []),
          ...(project.projectName === projectName ? (project.localStatus?.commits || []).map(commit => commit.cid).filter(Boolean) : []),
        ]))} />
        </aside>
        </div>
        </div>
        </div>

    </div>
    );
}

export default ProjectPage;
