import { rememberPrivateProject } from '../utils/privateProjects';
import { localAPI } from '../utils/localAPI';
import { PixelButton } from '../components/PixelUI';
import React, { useRef, useState } from 'react';
import { useWallet } from '../utils/WalletContext';
import { motion, useReducedMotion } from 'framer-motion';
import { useNavigate } from 'react-router-dom';
import PixelIcon from '../components/PixelIcon';
import HelpButton from '../components/HelpButton';
import HomeSvg from '../assets/home.svg';
import './CreateNewProject.css';

function isUnauthorized(error) {
    return [error, error?.error, error?.error?.error, error?.data?.originalError].some(
        cause => Number(cause?.code) === 4100 || /not been authorized/i.test(cause?.message || ''),
    );
}

const visibilityOptions = [
    { value: 'public', title: 'Public', hint: 'Anyone can view the files and history.', icon: 'project' },
    { value: 'private', title: 'Private', hint: 'Files and history require a password.', icon: 'lock' },
];

function ProjectVisibility({ isPrivate, onChange }) {
    return (
        <fieldset className='create-visibility'>
            <legend>Visibility</legend>
            <div className='create-visibility-options'>
                {visibilityOptions.map(({ value, title, hint, icon }) => (
                    <label className='create-visibility-choice' key={value}>
                        <input type='radio' name='visibility' value={value}
                            checked={isPrivate === (value === 'private')}
                            aria-label={title}
                            onChange={() => onChange(value === 'private')} />
                        <span className='create-visibility-card'>
                            <PixelIcon name={icon} size={21} />
                            <span><strong>{title}</strong><small>{hint}</small></span>
                            <span className='create-visibility-marker' aria-hidden='true' />
                        </span>
                    </label>
                ))}
            </div>
        </fieldset>
    );
}

const CreateNewProject = () => {
    const { contract, connectWallet, checkTransactionAccount } = useWallet();
    const [step, setStep] = useState(1);
    const [name, setName] = useState('');
    const [path, setPath] = useState('');
    const [load, setLoad] = useState(false);
    const [error, setError] = useState('');
    const [authorizationRequired, setAuthorizationRequired] = useState(false);
    const navigate = useNavigate();
    const reducedMotion = useReducedMotion();
    const [isPrivate, setPrivate] = useState(false);
    const [password, setPassword] = useState('');
    const [localOnly, setLocalOnly] = useState(false);
    const [storageBackend, setStorageBackend] = useState('ipfs');
    const prepared = useRef(null);


    const createProjectFunction = async () => {
        if (load) return;
        if (!contract && !localOnly) {
            setError('Connect your wallet before creating a project.');
            return;
        }
        if (typeof contract?.createBranch === 'function' &&
            (!/^[a-z0-9_ .-]{1,60}$/i.test(name) || name.startsWith('.') || name !== name.trim())) {
            setError('Use 1–60 letters, numbers, spaces, dashes, underscores, or dots for the project name.');
            return;
        }
        setError('');
        setAuthorizationRequired(false);
        setLoad(true);
        try {
            if (localOnly) {
                await localAPI('upload', { path, name, storage_backend: storageBackend });
                navigate('/local/' + encodeURIComponent(name));
                return;
            }
            await checkTransactionAccount();
            if (!prepared.current || !isPrivate) {
                prepared.current = await localAPI('upload', { path, name, storage_backend: storageBackend, ...(isPrivate && { private: true, password }) });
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

    const readyForFolder = name.trim().length > 3 && (!isPrivate || password.length >= 12);
    const preparedPrivateProject = isPrivate && Boolean(prepared.current);
    const readyToCreate = !load && path.trim().length > 3 && readyForFolder;

    function changeStep(next) {
        setError('');
        setAuthorizationRequired(false);
        setStep(next);
    }

    async function pastePath() {
        try {
            const text = await navigator.clipboard.readText();
            setPath(text.trim());
        } catch (_) {
            document.getElementById('create-project-folder')?.focus();
        }
    }

    function submit(event) {
        event.preventDefault();
        if (step === 1 && readyForFolder) changeStep(2);
        if (step === 2 && readyToCreate) createProjectFunction();
    }

    return (
        <div className='background create-project-background'>
            <main className='create-project-shell'>
                <header className='create-project-header'>
                    <button type='button' className='create-home-button' onClick={() => navigate('/')} aria-label='Home'>
                        <img className='HomeButton' src={HomeSvg} alt='' />
                    </button>
                    <div><PixelIcon name='project' size={23} /><strong>New project</strong></div>
                    <HelpButton />
                </header>
                <motion.section key={step} className='box-new-project create-project-panel'
                    initial={reducedMotion ? false : { opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }}>
                    <header className='create-setup-heading'>
                        <span className='create-step-label'>Step {step} of 2</span>
                        <h1>{step === 1 ? 'Project details' : 'Choose the project folder'}</h1>
                    </header>
                    <form className='pixel-dialog-form create-project-form' onSubmit={submit}>
                        {step === 1 ? <>
                            <label>
                                <span>Project name</span>
                                <input autoFocus value={name} onChange={event => setName(event.target.value)}
                                    className='newProjectInput' placeholder='Project name' maxLength={60} required />
                            </label>
                            <label><input type="checkbox" checked={localOnly} onChange={event => {setLocalOnly(event.target.checked);setPrivate(false);setPassword('');prepared.current=null;}} />Local checkout only</label>
                            {!localOnly && <ProjectVisibility isPrivate={isPrivate} onChange={value => {
                                setPrivate(value);
                                if (!value) setPassword('');
                            }} />}
                            <label>
                                <span>Project storage</span>
                                <select className='newProjectInput' value={storageBackend} onChange={event => {
                                    setStorageBackend(event.target.value);
                                    prepared.current = null;
                                }}>
                                    <option value='ipfs'>IPFS (Kubo)</option>
                                    <option value='stortor'>StorTor (Bettor and Relaytor)</option>
                                </select>
                            </label>
                            {isPrivate && (
                                <motion.div className='create-password-field'
                                    initial={reducedMotion ? false : { opacity: 0, y: 5 }} animate={{ opacity: 1, y: 0 }}>
                                    <label>
                                        <span>Project password</span>
                                        <input type='password' autoComplete='new-password' minLength={12} maxLength={1024}
                                            value={password} onChange={event => setPassword(event.target.value)}
                                            aria-describedby='create-password-hint' required />
                                    </label>
                                    <small id='create-password-hint'>Use at least 12 characters. Anyone with the password can view the project.</small>
                                </motion.div>
                            )}
                        </> : <>
                            <div className='create-project-summary'>
                                <PixelIcon name={isPrivate ? 'lock' : 'project'} size={19} />
                                <strong>{name}</strong>
                                <small>{localOnly ? 'Local only' : isPrivate ? 'Private' : 'Public'} · {storageBackend === 'ipfs' ? 'IPFS' : 'StorTor'}</small>
                            </div>
                            <label htmlFor='create-project-folder'><span>Local folder path</span></label>
                            <div className='create-path-row'>
                                <input id='create-project-folder' autoFocus value={path}
                                    onChange={event => { prepared.current = null; setPath(event.target.value); }}
                                    disabled={load || preparedPrivateProject} placeholder='/home/you/project'
                                    type='text' className='newProjectInput' aria-describedby='create-folder-hint' required />
                                <PixelButton type='button' disabled={load || preparedPrivateProject} onClick={pastePath}>
                                    Paste folder path
                                </PixelButton>
                            </div>
                            <small id='create-folder-hint'>Bonafile uses this folder to create the first snapshot.</small>
                        </>}
                        {error && (
                            <div className='create-project-feedback'>
                                <p role='alert'>{error}</p>
                                {authorizationRequired && <PixelButton type='button' disabled={load} onClick={reconnect}>Reconnect wallet</PixelButton>}
                            </div>
                        )}
                        <footer className='create-step-actions'>
                            {step === 2 && <PixelButton className='create-back-button' disabled={load || preparedPrivateProject} onClick={() => changeStep(1)}>Back</PixelButton>}
                            <PixelButton primary type='submit' disabled={step === 1 ? !readyForFolder : !readyToCreate}>
                                {load ? <><span className='project-head-spinner' aria-hidden='true' /> Creating project…</>
                                    : <>{step === 1 ? 'Continue' : 'Create project'} <PixelIcon name='next' size={17} /></>}
                            </PixelButton>
                        </footer>
                    </form>
                </motion.section>
            </main>
        </div>
    );
};

export default CreateNewProject;
