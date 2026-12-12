import { rememberPrivateProject } from '../utils/privateProjects';
import { localAPI } from '../utils/localAPI';
import { PixelPanel, PixelButton } from '../components/PixelUI';
import React, {useRef, useState} from 'react';
import { useWallet } from '../utils/WalletContext';
import { motion } from 'framer-motion';
import { useNavigate } from 'react-router-dom';
import "../css/spinnerGreen.css";
import PixelIcon from '../components/PixelIcon';
import HelpButton from '../components/HelpButton';
import HomeSvg from '../assets/home.svg';

function isUnauthorized(error) {
    return [error, error?.error, error?.error?.error, error?.data?.originalError].some(
        cause => Number(cause?.code) === 4100 || /not been authorized/i.test(cause?.message || ''),
    );
}

const CreateNewProject = () => {
    const { contract, connectWallet, checkTransactionAccount } = useWallet();
    const [step, setStep] = useState(1);
    const [name, setName] = useState("");
    const [path, setPath] = useState("")
    const [load, setLoad] = useState(false)
    const [error, setError] = useState('')
    const [authorizationRequired, setAuthorizationRequired] = useState(false);
    const navigate = useNavigate()
    const [isPrivate, setPrivate] = useState(false);
    const [password, setPassword] = useState('');
    const prepared = useRef(null);


    const createProjectFunction = async () => {
        if (load) return;
        if (!contract) {
            setError('Connect your wallet before creating a project.');
            return;
        }
        if (typeof contract.createBranch === 'function' &&
            (!/^[a-z0-9_ .-]{1,60}$/i.test(name) || name.startsWith('.') || name !== name.trim())) {
            setError('Use 1–60 letters, numbers, spaces, dashes, underscores, or dots for the project name.');
            return;
        }
        setError('');
        setAuthorizationRequired(false);
        setLoad(true);
        try {
            await checkTransactionAccount();
            if (!prepared.current || !isPrivate) {
                prepared.current = await localAPI('upload', isPrivate ? { path, name, private: true, password } : { path, name });
            }
            const { ipfsCID, name: storedName } = prepared.current;
            const projectID = storedName || name;
            const transaction = await contract.createProject(ipfsCID, projectID);
            await transaction.wait();
            if (storedName) {
                const { key, label } = await localAPI('unlock_project', { name: projectID, password });
                rememberPrivateProject(projectID, key, label);
                setPassword('');
            }
            let seedingWarning = '';
            try {
                await localAPI('seed_project', { name: projectID });
            } catch (seedError) {
                seedingWarning = seedError.message || 'Automatic local seeding failed.';
            }
            navigate(`/project/${encodeURIComponent(projectID)}`, {
                state: seedingWarning ? { seedingWarning } : undefined,
            });
        } catch (error) {
            if (isUnauthorized(error)) {
                setAuthorizationRequired(true);
                setError('Unlock your wallet and reconnect the account you want to use for this project.');
            } else {
                setError(error.reason || error.message || 'Could not create the project.');
            }
        } finally {
            setLoad(false);
        }
    };

    const reconnect = async () => {
        setLoad(true);
        try {
            const account = await connectWallet({ reauthorize: true });
            setAuthorizationRequired(false);
            setError(`Wallet reconnected as ${account}. Try creating the project again.`);
        } catch (error) {
            setError(error.message || 'Could not reconnect the wallet.');
        } finally {
            setLoad(false);
        }
    };

    const nextStep = () => {
        if (step !== 3) {
            setStep(step+1)
        } else {
            createProjectFunction()
        }
    }

    const pastePath = async () => {
        try {
            const text = await navigator.clipboard.readText();
            setPath(text);
        } catch (_) {
            // Move to the editable path step if clipboard access is unavailable.
        }
        setStep(3);
    }


    const getStep = () => {
        if (step === 1) {
            return (
                <motion.section className='box-new-project' initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }}>
                    <span className='create-step-label'>STEP 01 / 03</span>
                    <h1>Name your project</h1>
                    <p>Choose a short name people can recognize.</p>
                    <input autoFocus value={name} onChange={event => setName(event.target.value)}
                        type='text' className='newProjectInput' placeholder='Project name' maxLength={60} />
                    <label><input type='checkbox' checked={isPrivate} onChange={event => setPrivate(event.target.checked)} /> Private project</label>
                    {isPrivate && <label className='pixel-dialog-form'>
                        <span>Project password</span>
                        <input type='password' autoComplete='new-password' minLength={12} maxLength={1024}
                            value={password} onChange={event => setPassword(event.target.value)} />
                        <small>Use a strong password of at least 12 characters. Anyone with it can read the project.</small>
                    </label>}
                    <PixelButton primary className='create-step-button' disabled={name.trim().length <= 3 || (isPrivate && password.length < 12)} onClick={nextStep}>
                        Continue <PixelIcon name='next' size={17} />
                    </PixelButton>
                </motion.section>
            );
        }
        return (
            <motion.section className='box-new-project' initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }}>
                <span className='create-step-label'>STEP 0{step} / 03</span>
                <h1>Choose the project folder</h1>
                <p>Bonafile reads this folder to create the initial snapshot.</p>
                {step === 2 ? (
                    <div className='create-folder-actions'>
                        <PixelButton primary onClick={pastePath}><PixelIcon name='folder' size={18} /> Paste folder path</PixelButton>
                        <PixelButton onClick={() => setStep(3)}>Enter path manually</PixelButton>
                    </div>
                ) : (
                    <>
                        <input autoFocus value={path} onChange={event => { prepared.current = null; setPath(event.target.value); }}
                            disabled={load || (isPrivate && Boolean(prepared.current))} placeholder='/home/you/project' type='text' className='newProjectInput' />
                        <div className='create-step-actions'>
                            <PixelButton disabled={load || (isPrivate && Boolean(prepared.current))} onClick={() => setStep(2)}>Back</PixelButton>
                            <PixelButton primary disabled={load || path.trim().length <= 3} onClick={createProjectFunction}>
                                {load ? <span className='greenSpinner' id='loaderGreen' /> : <>Create project <PixelIcon name='next' size={17} /></>}
                            </PixelButton>
                        </div>
                    </>
                )}
            </motion.section>
        );
    }


    return (
    <div className='background create-project-background'>
        <main className='create-project-shell'>
        <header className='create-project-header'>
            <button type='button' className='create-home-button' onClick={() => navigate('/')} aria-label='Home'>
                <img className='HomeButton' src={HomeSvg} alt='' />
            </button>
            <div><PixelIcon name='project' size={23} /><span><strong>New project</strong><small>Set up a shared repository</small></span></div>
            <HelpButton />
        </header>
        {getStep()}
        {error && (
            <PixelPanel className="wallet-feedback">
                <p role="alert">{error}</p>
                {authorizationRequired && <PixelButton primary disabled={load} onClick={reconnect}>Reconnect wallet</PixelButton>}
            </PixelPanel>
        )}
        </main>
    </div>
    );
}

export default CreateNewProject;
