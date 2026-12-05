import { localAPI } from '../utils/localAPI';
import { motion, AnimatePresence  } from 'framer-motion';
import React, { useCallback, useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { useWallet } from '../utils/WalletContext';
import {ReactComponent as ParticipantsSvg} from '../assets/person-group-svgrepo-com.svg';
import {ReactComponent as ArrowDown} from '../assets/down-arrow-svgrepo-com.svg';
import Patch from '../assets/patch_gray.png'
import AddressAvatar from '../components/AddressAvatar';


function Home() {
  const { contract, account } = useWallet();
  const navigate = useNavigate();
  const [projectsJump, setProjectsJump] = useState({popular_projects: 0, recent_activity: 0});
  const [projectsHover, setProjectsHover] = useState({popular_projects: false, recent_activity: false});
  const [lastProjects, setLastProjects]  = useState({lastProjects: [], localProjects: []});
  function getFormatAddress(address, startLength = 6, endLength = 4) {
      if (!address) return '';

      const start = address.substring(0, startLength);
      const end = address.substring(address.length - endLength);

      return `${start}...${end}`;
  }

  const getLastProjects = useCallback(async () => {
    try {
      const lastProjectsNow = await contract.getLastProjects();
      const { projects: localProjects } = await localAPI('getLocalProjects');
      const processProject = async (projectName, projectsArray) => {
        const changes = await contract.getChangesOrProposals(projectName, true);
        const participants = await contract.getParticipants(projectName);
        projectsArray.push({ name: projectName, participants: participants.length, changes: changes.length });
      };

      const lastProjectsNowToSet = [];
      const popularProjects = [];

      await Promise.all(localProjects.map(async (projectName) => {
        await processProject(projectName, lastProjectsNowToSet);
      }));

      await Promise.all(lastProjectsNow.map(async (projectName) => {
        if (!localProjects.includes(projectName)) {
          await processProject(projectName, popularProjects);
        }
      }));

      setLastProjects({ lastProjects: popularProjects, localProjects: lastProjectsNowToSet });
    } catch (error) {
      console.error('Error:', error);
      setLastProjects({ lastProjects: [], localProjects: [] });
    }
  }, [contract]);

  useEffect(() => {
    getLastProjects();
  }, [getLastProjects]);

  return (
    <div className="background">
      <div name="pageOne" className='pageTwo center'>
      <div className='moveUp'>
        <div className='line lineGapHome'>
          <div className='box-search'>
            <h1 className='Title'>Search</h1>
            <input className='search' type="text"/>
          </div>
        </div>

        <div className='line lineGapHome'>
          <div className='box-projects'>
            <div onMouseEnter={() => {setProjectsHover({...projectsHover, popular_projects: lastProjects.lastProjects.length > 4 ? true : false})}} onMouseLeave={() => {setProjectsHover({...projectsHover, popular_projects: false, cursor: projectsHover.popular_projects ? "pointer" : "default"})}} className='TitleProjects'>
              <ArrowDown onClick={() => {setProjectsJump({...projectsJump, popular_projects: projectsJump.popular_projects+1 < lastProjects.lastProjects.length && projectsJump.popular_projects+4})}} style={{opacity: projectsHover.popular_projects ? "1" : "0", cursor: projectsHover.popular_projects ? "pointer" : "default"}} className="arrowDown" width={50} height={50}/>
              <h1 className='Title'>Popular Projects</h1>
              <ArrowDown onClick={() => {setProjectsJump({...projectsJump, popular_projects: projectsJump.popular_projects-1 > 0 && projectsJump.popular_projects-4})}} style={{opacity: projectsHover.popular_projects ? "1" : "0", cursor: projectsHover.popular_projects ? "pointer" : "default"}} className="arrowDown arrowUp" width={50} height={50}/>
            </div>
            {lastProjects.lastProjects.slice(projectsJump.popular_projects, projectsJump.popular_projects+4).map((project, index) => (
            <motion.div onClick={() => {navigate(`project/${encodeURIComponent(project.name)}`)}} key={index} whileHover={{scale: 1.05}} initial={{ scale: 0 }} animate={{ scale: 1 }} transition={{ type: "spring", duration: 0.7 }} className='project-box-load'>
              <span className='project-box-header'>{project.name.slice(0, 12)}</span>
              <div className='divProjectsHome'>
                <div className='centerProjectBox'>
                  <ParticipantsSvg className="svgParticipants" width={30} height={30}/>
                  <span className='spanProjectName'>{project.participants}</span>
                </div>
                <div className='centerProjectBox'>
                  <img className='patchPngGray' src={Patch} alt="Patches" />
                  <span className='spanProjectName'>{project.changes}</span>
                </div>
              </div>
            </motion.div>
            ))}
          </div>

          <div>
            <div onClick={() => navigate("/createNewProject")}>
            <AnimatePresence initial={false} mode='wait'>
            <motion.div key={"createNewProjectButton"} whileTap={{scale: 0.9}} initial={{ opacity: 0, scale: 0.8 }} animate={{ opacity: 1, scale: 1 }} exit={{scale: .91 }} transition={{ type: "spring", duration: 0.1 }} className='box-create-project'>
              <motion.h1 initial={{ opacity: 0, scale: 0.8 }} animate={{ opacity: 1, scale: 1 }} exit={{scale: 0.9, opacity: 0.2 }} transition={{ type: "spring", duration: 0.1 }}  key={"createNewProjectButtonH1"} className='Title TitleCreatePorject'>Create <br /> New Project</motion.h1>
            </motion.div>
            </AnimatePresence>
            </div>


            <motion.div transition={{ type: "spring", duration: 0.7 }} className='box-account'>
              <div onClick={() => navigate("/"+account)} className='centerSquare'>
                  <AddressAvatar address={account} size={60} />
              </div>
              <div className='addressBox'>
                  <span className='Address'>{getFormatAddress(account)}</span>
                  <span className='addressSpan'>Address</span>
              </div>
            </motion.div>
          </div>

          <div className='box-projects'>
            <div onMouseEnter={() => {setProjectsHover({...projectsHover, recent_activity: lastProjects.localProjects.length > 4 ? true : false})}} onMouseLeave={() => {setProjectsHover({...projectsHover, recent_activity: false})}} className='TitleProjects'>
              <ArrowDown onClick={() => {setProjectsJump({...projectsJump, recent_activity: projectsJump.recent_activity+1 < lastProjects.lastProjects.length && projectsJump.recent_activity+4})}} style={{opacity: projectsHover.recent_activity ? "1" : "0", cursor: projectsHover.recent_activity ? "pointer" : "default"}} className="arrowDown" width={50} height={50}/>
              <h1 className='Title'>Recent Activity</h1>
              <ArrowDown onClick={() => {setProjectsJump({...projectsJump, recent_activity: projectsJump.recent_activity-1 > 0 && projectsJump.recent_activity-4})}} style={{opacity: projectsHover.recent_activity ? "1" : "0", cursor: projectsHover.recent_activity ? "pointer" : "default"}} className="arrowDown arrowUp" width={50} height={50}/>
            </div>
            {lastProjects.localProjects.map((project, index) => (
            <motion.div onClick={() => {navigate(`project/${encodeURIComponent(project.name)}`)}} key={index} whileHover={{scale: 1.05}} initial={{ scale: 0 }} animate={{ scale: 1 }} transition={{ type: "spring", duration: 0.7 }} className='project-box-load'>
              <span className='project-box-header'>{project.name.slice(0, 12)}</span>
              <div className='divProjectsHome'>
                <div className='centerProjectBox'>
                  <ParticipantsSvg className="svgParticipants" width={30} height={30}/>
                  <span className='spanProjectName'>{project.participants}</span>
                </div>
                <div className='centerProjectBox'>
                  <img className='patchPngGray' src={Patch} alt="Patches" />
                  <span className='spanProjectName'>{project.changes}</span>
                </div>
              </div>
            </motion.div>
            ))}

          </div>
        </div>
      </div>
      </div>
    </div>
  );
}

export default Home;
