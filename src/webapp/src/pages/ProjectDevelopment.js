import { privateLabel } from '../utils/privateProjects';
import { formatAddress } from '../utils/formatAddress';
import { localAPI } from '../utils/localAPI';
import React, { useCallback, useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import { motion } from 'framer-motion';
import { useNavigate } from 'react-router-dom';
import LeftArrowSvg from '../assets/leftArrow.svg';
import Show from '../assets/show.svg?react';
import { useWallet } from '../utils/WalletContext';
import HomeSvg from '../assets/home.svg';
import ModalChanges from '../components/ModalChanges';
import ProjectUpdateDialog from '../components/ProjectUpdateDialog';
import WorktreePanel from '../components/WorktreePanel';
import ReviewQueues from '../components/ReviewQueues';
import CommitHistory from '../components/CommitHistory';
import TokenDistributionPanel from '../components/TokenDistributionPanel';
import useTokenDistribution from '../hooks/useTokenDistribution';
import "../css/spinnerWhite.css";
import AddressAvatar from '../components/AddressAvatar';
import useLiveUpdates from '../hooks/useLiveUpdates';
import { PrivateProjectLock } from '../components/PrivateProjectGate';
import HelpButton from '../components/HelpButton';
import PixelIcon from '../components/PixelIcon';
import { pixelMotion } from '../components/PixelUI';


function ProjectDevelopment() {
  const navigate = useNavigate();
  const { projectName } = useParams();
  const { contract, account, isConnected } = useWallet();
  const [uploadLoad, setUploadLoad] = useState(false);
  const [ChangeProposals, setChangeProposals] = useState([]);
  const [loading, setLoading] = useState(true);
  const [projectState, setProjectState] = useState({});
  const [localProject, setLocalProject] = useState({unSavedChanges: false, myChanges: []})
  const { distribution, refresh: refreshDistribution, changeAmount, distribute, claim, start } =
    useTokenDistribution(contract, projectName, account);
  const [isModalOpen, setModalOpen] = useState(false);
  const [isModalUpdateOpen, setModalUpdateOpen] = useState(false);
  const [worktreeRevision, setWorktreeRevision] = useState(0);
  const [reviewRevision, setReviewRevision] = useState(0);
  const reviewWorkflow = typeof contract?.getReview === 'function';
  const [clickedChangeProposal, setClickedChangeProposal] = useState(false);
  const [clickedLocalChange, setClickedLocalChange] = useState(false);

  const getChangeProposals = useCallback(async () => {
    const cids = await contract.getChangesOrProposals(projectName, false);
    const proposals = await Promise.all(cids.map(async cid => {
      const [changeMaker, voted, votes, metadata] = await Promise.all([
        contract.getChangeMaker(projectName, cid),
        contract.isVoted(account, cid, true, projectName),
        contract.getChangeVotes(cid, true, projectName),
        localAPI('get_patch_info', { patch: cid }).catch(() => ({ info: {} })),
      ]);
      return { cid, changeMaker, voted, votes: Number(votes), ...metadata.info };
    }));
    setChangeProposals(proposals);
  }, [contract, projectName, account]);

  function openModal() {
    getMyChanges().catch(error => console.error('Error loading saved patches:', error));
    setModalOpen(true);
  }

  function closeModal() {
    setModalOpen(false);
  }


  async function openModalUpdate() {
    setModalUpdateOpen(true);
    setProjectState({ loading: true, error: '' });
    try {
      const [changes, worktree] = await Promise.all([
        contract.getChangesOrProposals(projectName, true),
        localAPI('worktree_status', { name: projectName }),
      ]);
      const data = await localAPI('search_conflicts', { name: projectName, changes });
      const { files, folders } = data.conflicts;
      setProjectState({
        state: data.message,
        changes,
        localCommits: worktree.status?.commits || [],
        stagedCount: worktree.status?.staged?.length || 0,
        unstagedCount: worktree.status?.unstaged?.length || 0,
        incomingCount: Math.max(0, changes.length - (worktree.status?.changes?.length || 0)),
        aheadCount: Math.max(0, (worktree.status?.commits || []).filter(commit => !commit.submitted).length),
        tracked: worktree.tracked,
        conflicts: {
          files: Object.fromEntries(Object.entries(files).map(([folder, names]) =>
            [folder, names.map(filename => ({ filename, action: -1 }))])),
          folders: folders.map(foldername => ({ foldername, action: -1 })),
        },
        error: '',
      });
    } catch (error) {
      setProjectState({ error: error.message });
    }

  }

  function chooseResolution(folder, index, action) {
    setProjectState(previous => {
      const { files, folders } = previous.conflicts;
      const choose = (entry, i) => i === index ? { ...entry, action } : entry;
      const conflicts = folder === null
        ? { files, folders: folders.map(choose) }
        : { folders, files: { ...files, [folder]: files[folder].map(choose) } };
      return { ...previous, conflicts, error: '' };
    });
  }

  function closeModalUpdate() {
    setModalUpdateOpen(false);
  }


  const getMyChanges = useCallback(async () => {
    let changesCIDsTemp = await contract.getChangesOrProposals(projectName, true);

    try {
      const data = await localAPI('get_my_changes', { name: projectName, patches: changesCIDsTemp });
      if (data.message === 353) {
        setLocalProject({ myChanges: [], unSavedChanges: false });
        setProjectState({ state: 353 });
      } else {
        setLocalProject({ myChanges: data.my_changes, unSavedChanges: data.unSavedChanges });
      }

    } catch (error) {
      console.error('Error:', error);
    }
  }, [contract, projectName]);

  async function acceptChange() {
    const transaction = await contract.acceptChangeProposal(clickedChangeProposal, projectName);
    await transaction.wait();
    try {
      await localAPI('accept_change', { name: projectName, patch: clickedChangeProposal });

    } catch (error) {
      console.error('Error:', error);
    }

    navigate(`/project/${encodeURIComponent(projectName)}`);
  }


  async function voteForChange() {
    const transaction = await contract.voteForChangeProposal(clickedChangeProposal, true, projectName);
    await transaction.wait();
    await getChangeProposals();
  }

  async function RemoveVote() {
    const transaction = await contract.removeVote(clickedChangeProposal, true, projectName);
    await transaction.wait();
    await getChangeProposals();
  }


  async function uploadChange() {
    setUploadLoad(true);
    try {
      if (!clickedLocalChange) {
        return -1;
      }

      const draft = { name: projectName, change_name: clickedLocalChange };
      const data = await localAPI('upload_changes', { ...draft, keep_visible: true });
      const transaction = await contract.uploadChangeProposal(data['ipfsCID'], projectName);

      await transaction.wait();
      await localAPI('confirm_upload', draft);
      closeModal();
      await getChangeProposals();
      await getMyChanges();
    } catch (error) {
      console.error('Error:', error);
    } finally {
      setUploadLoad(false);
    }
  }

  async function deleteChange() {
    try {
      if (!clickedLocalChange) {
        return -1;
      }

      await localAPI('delete_change', { name: projectName, change_name: clickedLocalChange });
    } catch (error) {
      console.error('Error:', error);
    }

    await getMyChanges()
  }

  async function syncProject() {
    const accepted = await contract.getChangesOrProposals(projectName, true);
    const status = await localAPI('worktree_status', { name: projectName });
    const localCommits = status.status?.commits || [];
    const next = localCommits.find(commit => !commit.submitted && !commit.cid);
    if (next) {
      const { ipfsCID } = await localAPI('publish_commit', {
        name: projectName, commit_id: next.id, changes: accepted,
      });
      const pending = await contract.getChangesOrProposals(projectName, false);
      if (!pending.includes(ipfsCID) && !accepted.includes(ipfsCID)) {
        if (typeof contract.proposeBranchCommit === 'function') {
          const mayPropose = projectName.includes('@')
            ? (await contract.branchMaintainer(projectName)).toLowerCase() === account?.toLowerCase()
            : Number(await contract.getBalance(account, projectName)) > 0;
          if (!mayPropose) throw new Error('You need commit proposal permission for this branch.');
          const { historyHash } = await import('../utils/historyHash');
          const tx = await contract.proposeBranchCommit(projectName, ipfsCID, historyHash(accepted));
          await tx.wait();
        } else {
          const tx = await contract.uploadChangeProposal(ipfsCID, projectName);
          await tx.wait();
        }
      }
      await localAPI('confirm_commit', { name: projectName, commit_id: next.id, patch: ipfsCID });
    }
    const latest = await contract.getChangesOrProposals(projectName, true);
    const { files, folders } = (await localAPI('search_conflicts', { name: projectName, changes: latest })).conflicts;
    const conflictCount = folders.length + Object.values(files).flat().length;
    if (conflictCount > 0) {
      setProjectState(previous => ({
        ...previous, changes: latest,
        conflicts: {
          files: Object.fromEntries(Object.entries(files).map(([folder, names]) =>
            [folder, names.map(filename => ({ filename, action: -1 }))])),
          folders: folders.map(foldername => ({ foldername, action: -1 })),
        }, error: '', syncMessage: next ? 'Commit sent for review. Resolve incoming file conflicts below.' : 'Resolve incoming file conflicts below.',
      }));
    } else {
      await localAPI('update_project', { name: projectName, changes: latest });
      setProjectState(previous => ({ ...previous, state: 354, changes: latest, conflicts: null,
        error: '', syncMessage: next ? 'Commit sent for review. Incoming changes applied.' : 'Incoming changes applied.' }));
      setWorktreeRevision(value => value + 1);
    }
    setReviewRevision(value => value + 1);
  }

  async function updateProject() {
    try {
      await localAPI('update_project', { name: projectName, changes: projectState.changes, conflicts: projectState.conflicts });

      closeModalUpdate();
      setWorktreeRevision(current => current + 1);
      fetchData();
    } catch (error) {
      setProjectState(previous => ({ ...previous, error: error.message }));
    }
  }

  const fetchData = useCallback(async () => {
    if (!isConnected || !contract) return;
    try {
      await Promise.all([reviewWorkflow ? null : getChangeProposals(), refreshDistribution()]);
    } catch (error) {
      console.error('Error loading project:', error);
    } finally {
      setLoading(false);
    }
  }, [isConnected, contract, getChangeProposals, refreshDistribution, reviewWorkflow]);

  const refreshFromLiveEvent = useCallback(() => {
    setWorktreeRevision(current => current + 1);
    setReviewRevision(current => current + 1);
    fetchData();
    getMyChanges();
  }, [fetchData, getMyChanges]);

  useLiveUpdates(projectName, contract, refreshFromLiveEvent);

  useEffect(() => {
    fetchData();
  }, [fetchData]);

    return (
        <div className='background development-background'>
        <ModalChanges isOpen={isModalOpen} closeModal={closeModal}>
        <div className='modalFlex'>
          <div className=''>
            <div className='headerModalChanges'>
            <span className='HeaderModal'>[ Local Patches ]</span>
            {localProject.unSavedChanges ? <span className='unSavedChangesHeader'>Un Saved Changes Found</span> : null}
            </div>
            <div className='modalFlex gap'>
            {localProject.myChanges.map((myChange, index) => (
              <div onClick={() => {clickedLocalChange !== myChange ? setClickedLocalChange(myChange) : setClickedLocalChange(false)}} className={`FileLine centerText ${clickedLocalChange === myChange ? "brightBackground" : null}`} key={index}>
                <label className='CIDtext FileText'>{myChange}</label>
              </div>
            ))}
            </div>
          </div>

          <div className='boxesDownload'>
            <motion.div onClick={() => {closeModal()}} className='projectHeader HomeButtonDiv'>
            <img className="HomeButton" src={LeftArrowSvg } alt="" />
            </motion.div>

            <motion.div onClick={() => {uploadChange()}} className={`${uploadLoad && "uploadButton"} projectHeader HomeButtonDiv`}>
            {!uploadLoad ? <h1>Upload</h1> : <div className='uploadButton' id='loaderWhite'/>}
            </motion.div>

            <motion.div onClick={() => {deleteChange()}} className='projectHeader HomeButtonDiv'>
            <h1>Delete</h1>
            </motion.div>

          </div>
        </div>
        </ModalChanges>

        <ProjectUpdateDialog
          open={isModalUpdateOpen}
          projectState={projectState}
          onClose={closeModalUpdate}
          onChooseResolution={chooseResolution}
          onUpdate={updateProject}
          onSync={syncProject}
        />

        <div className='DistributionAndDev review-workspace'>
          <div className='onSide'>
          <div className='lineShort'>
            <div className='projectHeaderLineProposals'>
                <motion.button type='button' whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} onClick={() => {navigate('/')}} className='BackgroundHome projectHeader HomeButtonDiv'>
                    <img className="HomeButton" src={HomeSvg} alt="" />
                </motion.button>

                <motion.button type='button' whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} onClick={() => {navigate(`/project/${encodeURIComponent(projectName)}`)}} className='projectHeader HomeButtonDiv'>
                    <img className="HomeButton" src={LeftArrowSvg} alt="" />
                </motion.button>

                <div className='projectHeader development-context'>
                  <span><strong>Development</strong><small>{privateLabel(projectName)}</small></span>
                </div>

                {projectState.state !== 353 ?
                <>
                <motion.button type='button' onClick={openModalUpdate} whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} className='projectHeader toTheEnd changesButton'>
                    <h1><PixelIcon name='sync' size={19} /> Sync</h1>
                </motion.button>

                {!reviewWorkflow && <motion.button type='button' onClick={openModal} whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} className='projectHeader toTheEnd changesButton'>
                    <h1><PixelIcon name='commit' size={19} /> Saved patches</h1>
                </motion.button>}
                </>
                :
                <div className='projectHeader toTheEnd changesButton'>
                  <h1>not downloaded</h1>
                </div>}
                {account && <motion.button type='button' aria-label='Open wallet profile' title='Profile'
                  onClick={() => navigate(`/${account}`)} whileTap={{ scale: 0.97 }} whileHover={{ y: -2 }} transition={pixelMotion}
                  className='projectHeader development-account-button'>
                  <AddressAvatar address={account} size={32} />
                </motion.button>}
                <PrivateProjectLock />
                <HelpButton className='projectHeader' />
            </div>

            <WorktreePanel
              refreshKey={worktreeRevision}
              name={projectName}
              contract={contract}
              onPublish={reviewWorkflow ? () => setReviewRevision(current => current + 1) : getChangeProposals}
              onUpdate={openModalUpdate}
            />
            {reviewWorkflow ? (
              <ReviewQueues name={projectName} contract={contract} account={account} refreshKey={reviewRevision}
                onAccepted={() => {
                  setWorktreeRevision(current => current + 1);
                  setReviewRevision(current => current + 1);
                }} />
            ) : (
            <div className={ChangeProposals.length > 0 ? "projectListProposals" : "projectListProposals ListOfPatchesNo"}>
            {!loading ? <>
            {ChangeProposals.length > 0 ? ChangeProposals.map((item, index) => (

                (item.cid !== clickedChangeProposal ?
                <div key={index} onClick={() => {setClickedChangeProposal(item.cid)}} className='FileLine gapLine'>
                <span className='FileText'>{item.title || formatAddress(item.cid)}</span>
                <span className='FileTextVL'>|</span>
                <span className='FileText'>Change Proposal</span>
                </div> :
                <div onClick={() => {setClickedChangeProposal(false)}} className='clickChangeProposal'>
                  <span className='spanClickedAddr'>{!item.voted ? formatAddress(item.cid, 5, 4) : formatAddress(item.cid, 3, 2)}</span>
                  {item.title && <span className='FileText'>{item.title}</span>}
                  {item.description && <span className='worktree-description'>{item.description}</span>}
                  <div className='centerClickedButtons'>
                    <span className='buttonFileLineChangeProposalVoted FileText'>{(100*(item.votes / distribution.totalTokens)).toFixed(2)}%</span>
                    <span className='FileTextVL'>|</span>
                    <span onClick={(e) => {if (!item.voted) {e.stopPropagation(); voteForChange();} else {e.stopPropagation(); RemoveVote();}}} className='nowrap buttonFileLineChangeProposal FileText'>{item.voted ? "Remove Vote" : "Vote"}</span>
                    <span className='FileTextVL'>|</span>
                    <Show width={40} height={40} onClick={(e) => {e.stopPropagation(); navigate(`/project/${encodeURIComponent(projectName)}/changeProposal/${item.cid}`)}} className='FileText buttonFileLineChangeProposal'/>
                    <span className='FileTextVL'>|</span>
                    <div className='center' onClick={() => {navigate(`/${item.changeMaker}`)}}>
                      <AddressAvatar address={item.changeMaker} size={33} />
                    </div>

                    {100*(item.votes / distribution.totalTokens) > 50 && <>
                    <span className='FileTextVL'>|</span>
                    <span onClick={(e) => {e.stopPropagation(); acceptChange()}} className='buttonFileLineChangeProposal FileText'>Accept</span>
                    </>}
                    </div>
                </div>
                ))) : <h1 className='ListOfPatchesNoText'>[ Change Proposals ]</h1>}
            </> : <div id="loader"></div>}
            </div>
            )}
            {reviewWorkflow && <CommitHistory name={projectName} contract={contract} refreshKey={worktreeRevision} />}
          </div>

          <TokenDistributionPanel
            distribution={distribution}
            onChangeAmount={changeAmount}
            onDistribute={distribute}
            onClaim={claim}
            onStart={start}
          />
        </div>
        </div>

        </div>
    );
}

export default ProjectDevelopment;
