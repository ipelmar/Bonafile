import React, { useCallback, useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import { useWallet } from '../utils/WalletContext';
import {ReactComponent as ParticipantsSvg} from '../assets/person-group-svgrepo-com.svg'
import Patch from '../assets/patch_gray.png'
import { useNavigate } from 'react-router-dom';
import { motion } from 'framer-motion';
import {ReactComponent as HomeSvg} from '../assets/home.svg';
import AddressAvatar from '../components/AddressAvatar';
import PixelIcon from '../components/PixelIcon';
import { pixelMotion } from '../components/PixelUI';
import HelpButton from '../components/HelpButton';

const AccountPage = () => {
    const [projects, setProjects] = useState([]);
    const navigate = useNavigate()
    const { accountAddress } = useParams();
    const { contract  } = useWallet();


    const isUserParticipateInProject = useCallback(async (projectName, addr, changes) => {
        for (let index = 0; index < changes.length; index++) {
            const changeMakerAddress = await contract.getChangeMaker(projectName, changes[index]);
            if (addr.toLowerCase() === changeMakerAddress.toLowerCase()) {
                return true;
            }
        }

        return false;
    }, [contract]);


    const getRecentActivity = useCallback(async () => {
        const lastProjectsNow = await contract.getLastProjects();
        let projectsParticipatedIn = [];

        for (const projectName of lastProjectsNow) {
            let changes = await contract.getChangesOrProposals(projectName, true);
            const participate = await isUserParticipateInProject(projectName, accountAddress, changes);

            if (participate) {
                const participants = await contract.getParticipants(projectName);
                projectsParticipatedIn.push({name: projectName, participants: participants.length, changes: changes.length });
            }
        }
        setProjects(projectsParticipatedIn);
    }, [accountAddress, contract, isUserParticipateInProject]);


    function getFormatAddress(address, startLength = 6, endLength = 4) {
        if (!address) return '';

        const start = address.substring(0, startLength);
        const end = address.substring(address.length - endLength);

        return `${start}...${end}`;
    }

    useEffect(() => {
        getRecentActivity()
    }, [getRecentActivity]);

    return (
    <div className='background account-background'>
        <main className='DistributionAndDev account-workspace'>
            <div className='accountDiv'>
                <div className='leftSideAccount'>
                    <div className='accountBox'>
                        <div className='centerSquare'>
                            <AddressAvatar address={accountAddress} size={60} />
                        </div>
                        <div className='addressBox'>
                            <span className='Address'>{getFormatAddress(accountAddress)}</span>
                            <span className='addressSpan'>Address</span>
                        </div>
                    </div>

                    <div className='account-nav-actions'>
                        <motion.button type='button' aria-label='Back to projects' whileTap={{scale: 0.97}} whileHover={{y: -2}} transition={pixelMotion} onClick={() => {navigate('/')}} className='projectHeaderAccount'>
                            <HomeSvg width={23} height={23}/><span>Back to projects</span>
                        </motion.button>
                        <HelpButton />
                    </div>
                </div>

                <div className='accountRecentActivityBox'>
                    <h1 className='account-section-heading'><PixelIcon name='commit' /> Recent activity <small>{projects.length}</small></h1>
                    <div className='projectsBoxesAccount'>
                    {projects.map((project, index) => (
                        <button type='button' onClick={() => {navigate(`/project/${encodeURIComponent(project.name)}`)}} key={index} className='projectBoxAccount'>
                            <span className='spanProjectName'>{project.name}</span>
                            <div className="participantsDiv">
                            <ParticipantsSvg className="svgParticipants" width={30} height={30}/>
                            <span className='spanProjectName'>{project.participants}</span>

                            <img className='patchPngGray' src={Patch} alt="Patches" />
                            <span className='spanProjectName'>{project.changes}</span>
                            </div>
                        </button>
                    ))}
                    </div>
                </div>
            </div>
        </main>
    </div>
    );
}

export default AccountPage;
