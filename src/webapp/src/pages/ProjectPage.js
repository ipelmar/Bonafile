import { localAPI } from '../utils/localAPI';
import React, { useCallback, useEffect, useState } from 'react';
import { useParams } from 'react-router-dom'
import { useWallet } from '../utils/WalletContext';
import { motion } from 'framer-motion';
import HomeSvg from '../assets/home.svg';
import { useNavigate } from 'react-router-dom';
import CodeEditor from '../components/CodeEditor';
import ProjectFiles from '../components/ProjectFiles';
import ProjectOverview from '../components/ProjectOverview';
import PixelIcon from '../components/PixelIcon';
import { pixelMotion } from '../components/PixelUI';
import RepositoryBranches from '../components/RepositoryBranches';
import ProjectHistoryDialog from '../components/ProjectHistoryDialog';
import "../css/spinner.css"
import AddressAvatar from '../components/AddressAvatar';
import HelpButton from '../components/HelpButton';


const ipfsGateway = (process.env.REACT_APP_IPFS_GATEWAY || 'https://ipfs.io/ipfs').replace(/\/$/, '');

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
    const { contract, account } = useWallet();
    const reviewWorkflow = typeof contract?.getReview === 'function';
    const navigate = useNavigate()
    const [project, setProject] = useState({changes: [], projectName: "", state: -1, files: [], directories: [], path: ''});
    const [projectTeam, setProjectTeam] = useState({ description: '', participants: [], maintainer: '' });
    const { projectName, changeProposalOrGoBack, value } = useParams();
    const [fileContent, setFileContent] = useState({content: false, fileName: ""})
    const [isModalOpen, setModalOpen] = useState(false);
    const [loading, setLoading] = useState(true);


    const openModal = () => {
      setModalOpen(true);
    };

    const closeModal = () => {
      setModalOpen(false);
    };

    const getChangeProcess = useCallback(async (changeCID) => {
      const changeMaker = await contract.getChangeMaker(projectName, changeCID);
      const isVoted = await contract.isVoted(account, changeCID, false, projectName);
      let votesToRemove = await contract.getChangeVotes(changeCID, false, projectName);
      let totalTokens = await contract.getTotalTokens(projectName);
      votesToRemove = votesToRemove.toNumber();
      totalTokens = totalTokens.toNumber();

      const votesToRemovePercentage = parseFloat(100*(votesToRemove/totalTokens)).toString()
      return {cid: changeCID, changeMaker: changeMaker, votesToRemove: votesToRemovePercentage, voted: isVoted}
    }, [account, contract, projectName]);


    const getProjectDetails = useCallback(async () => {
      setLoading(true)
      const accepted = await contract.getChangesOrProposals(projectName, true);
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
      let changes = accepted;
      if (changeProposalOrGoBack === 'changeProposal') {
        changes = [...accepted, value];
      } else if (changeProposalOrGoBack === 'goBack') {
        changes = accepted.slice(0, Number(value) + 1);
      }
      const objectsList = await Promise.all(
        changes.map(async (changeCID) => {
            return await getChangeProcess(changeCID);
        })
      );
      let currentProjectState = {state: -1, projectName: projectName, changes: objectsList, files: [], directories: [], path: ''}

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
          const readme = currentProjectState.files.find(file => /^README(?:\.md)?$/i.test(file.replaceAll('\\', '/')));
          if (readme) {
            try {
              const content = await localAPI('get_file', { changes, file_name: readme });
              setProjectTeam(previous => ({ ...previous, description: readmeDescription(content.file) }));
            } catch (error) {
              console.info('No readable project README found:', error);
              setProjectTeam(previous => ({ ...previous, description: '' }));
            }
          } else {
            setProjectTeam(previous => ({ ...previous, description: '' }));
          }
          if (currentProjectState.state !== 353 && !changeProposalOrGoBack) {
            const { status } = await localAPI('worktree_status', { name: projectName });
            currentProjectState.unstaged = status?.unstaged || [];
          }

        } catch (error) {
            console.error('Error uploading file:', error);
        }

      } catch (error) {
          console.error("Can't get project details", error);
      }
      setProject(currentProjectState)
      setLoading(false)

  }, [changeProposalOrGoBack, contract, getChangeProcess, projectName, value]);

  const downloadProject = async folderPath => {
    if (changeProposalOrGoBack) throw new Error('Download the project from its main page.');
    await localAPI('download_project', {
      changes: project.changes.map(change => change.cid),
      file_name: project.projectName,
      path: folderPath,
    });
    await getProjectDetails();
  }

  const getFileContent = async(file_name) => {
    try {

      const data = await localAPI('get_file', { "changes": project.changes.map(change => change.cid), "file_name": file_name });
      if (data["cid"] !== undefined) {
        setFileContent({content: {cid: data["cid"]}, fileName: file_name})
      } else {
        setFileContent({content: data["file"], fileName: file_name})
      }
    } catch (error) {
        console.error('Error uploading file:', error);
    }
  }

  const getState = () => {
    if (project.state === 353) {
      return "Not Downloaded"
    } else if (project.state === 354) {
      return "Latest Version"
    } else if (project.state === 351) {
      return "Need Update"
    }
  }

  useEffect(() => {
      try {
          getProjectDetails()
      } catch (error) {
          console.error('Error uploading file:', error);
      }
  }, [getProjectDetails]);


  const getClassFoldersOrText = () => {
    if (fileContent.content === false) {
      return project.files.length > 0 ? "projectListProposals" : 'projectListProposals ListOfPatchesNo'
    } else {
      return "projectListProposalsCode"
    }
  }

  const goBack = (index) => {
    navigate(`/project/${encodeURIComponent(projectName)}/goBack/${index}`);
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
          changes={project.changes}
          reviewWorkflow={reviewWorkflow}
          onPreview={goBack}
          onVoteRemoval={voteToChangeRemoval}
          onAcceptRemoval={acceptChangeRemoval}
          onOpenAuthor={address => navigate(`/${address}`)}
          onDownload={changeProposalOrGoBack ? null : downloadProject}
        />

        <div className='lineProjectPage project-workspace'>
        <div className='onSideProjectPage'>
        <div className='projectHeaderLineProposals'>
          <motion.button type='button' whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} onClick={() => {navigate('/')}} className='projectHeader HomeButtonDiv'>
              <img className="HomeButton" src={HomeSvg} alt="" />
          </motion.button>

          <div className='projectHeader'>
            {project.projectName !== "" && <h1 className='CIDtextHeader'>{project.projectName}</h1>}
            {project.projectName === "" && <h1>Loading project</h1>}
          </div>

          <div className='projectHeader toTheEnd'>
            {project.state === -1 && <h1>Loading…</h1>}
            {project.projectName !== "" && <h1 className='nowrap'>{getState()}</h1>}

          </div>

          <motion.button type='button' onClick={openModal} whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} className='projectHeader changesButton'>
            <h1><PixelIcon name='commit' size={18} /> History</h1>
          </motion.button>

          <motion.button type='button' onClick={() => navigate(`/project/${encodeURIComponent(projectName)}/development`)} whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} className='projectHeader toTheEnd changesButton'>
            <h1><PixelIcon name='branch' size={18} /> Development</h1>
          </motion.button>

          <motion.button type='button' aria-label='Open wallet profile' onClick={() => navigate(`/${account}`)} whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} className='projectHeader accountButton toTheEnd'>
            <div className='accountLogo'>
              <AddressAvatar address={account} size={36} />
            </div>
          </motion.button>
          <HelpButton className='projectHeader' />

        </div>

        <div className='project-content-layout'>
        <div className={`${getClassFoldersOrText()} project-file-panel`}>
        {!loading ?
        <>
        {fileContent.content === false ? <>
        <ProjectFiles
          files={project.files}
          directories={project.directories}
          currentPath={project.path}
          unstaged={project.unstaged}
          onOpenFolder={path => setProject(current => ({ ...current, path }))}
          onOpenFile={getFileContent}
        />
        </> :
        <div className='divText'>
          {typeof fileContent.content !== "object" ?
            CodeEditor(fileContent.content, "javaScript")
            : <div className='sizePhotoFromIPFS'><img className='showPhoto' src={`${ipfsGateway}/${fileContent.content.cid}/`} alt=""/></div>
          }
          <div className="goBackFromTextButton">
            <span className='cursor' onClick={() => {setFileContent({content: false, file_name: ""})}}> Go back </span> <span> | {fileContent.fileName} </span>
          </div>
        </div>
        }</>
        : <div id="loader"></div>} </div>

        <aside className='project-sidebar'>
        {!changeProposalOrGoBack && <ProjectOverview
          name={projectName}
          description={projectTeam.description}
          participants={projectTeam.participants}
          maintainer={projectTeam.maintainer}
          changes={project.changes}
        />}
        {!changeProposalOrGoBack && <RepositoryBranches key={projectName} contract={contract} projectName={projectName} />}
        </aside>
        </div>
        </div>
        </div>

    </div>
    );
}

export default ProjectPage;
