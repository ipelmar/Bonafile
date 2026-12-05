import { localAPI } from '../utils/localAPI';
import WalletBalance from '../components/WalletBalance';
import { PixelPanel, PixelButton } from '../components/PixelUI';
import React, {useState} from 'react';
import { useWallet } from '../utils/WalletContext';
import { motion, AnimatePresence } from 'framer-motion';
import CompleteSvg from '../assets/complete-svgrepo-com.svg';
import HomeSvg from '../assets/homeDark.svg';
import { useNavigate } from 'react-router-dom';
import "../css/spinnerGreen.css";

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
            const { ipfsCID } = await localAPI('upload', { path, name });
            const transaction = await contract.createProject(ipfsCID, name);
            await transaction.wait();
            navigate(`/project/${encodeURIComponent(name)}`);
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
        const text = await navigator.clipboard.readText();
        setPath(text)
        setStep(step+1)
    }


    const getStep = () => {
        if (step === 1) {
        return (
            <div className='center-new-project'>
            <motion.div whileHover={{scale: 1.05}} initial={{ scale: 0 }} animate={{ scale: 1 }} transition={{ type: "spring", duration: 0.7 }} style={{cursor: "default"}} className='box-new-project'>
                <h1>Project Name</h1>
                <input onChange={(e) => setName(e.target.value)} type="text" className="newProjectInput" />
            </motion.div>
            <AnimatePresence initial={false} mode='wait'>
            {name.length > 3 ? (
            <motion.div key={"divSVG"} exit={{y: 10}} whileHover={{scale: 1.05}} initial={{y: 0 }} animate={{y: 210}} transition={{ type: "spring", duration: 0.7 }} onClick={() => nextStep()} className='button-new-project'>
                <motion.img  transition={{ type: "spring", duration: 1.5 }} initial={{opacity: -1 }} animate={{opacity: 1}} key={"svgSVG"} className='arrowDown' src={CompleteSvg} alt="" />
            </motion.div>
            ) : <></>}
            </AnimatePresence>
            </div>

        )} else if (step === 2 || step === 3) {
        return (
            <div className='center-new-project'>
            <motion.div style={{cursor: "default"}} whileHover={{scale: 1.05}} initial={{ scale: 0 }} animate={{ scale: 1 }} transition={{ type: "spring", duration: 0.7 }} className='box-new-project'>
                <h1>Project Initial Folder</h1>
                {step === 2 ?
                <div onClick={(e) => {pastePath(e)}} style={{cursor: "pointer"}} className="newProjectInput">
                    <span className='pastePathButton'>Paste Project Path</span>
                </div>
                :<input value={path} onChange={(e) => setPath(e.target.value)} placeholder='Project Path' type="text" className="newProjectInput" />}
            </motion.div>

            <AnimatePresence initial={false} mode='wait'>
            {path.length > 3 ? (
                <motion.div key={"divSVG"} exit={{y: 10}} whileHover={{scale: 1.05}} initial={{y: 0 }} animate={{y: 210}} transition={{ type: "spring", duration: 0.7 }} onClick={() => nextStep()} className='button-new-project'>
                    {!load ? <motion.img transition={{ type: "spring", duration: 1.5 }} initial={{opacity: -1 }} animate={{opacity: 1}} key={"svgSVG"} className='arrowDown' src={CompleteSvg} alt="" /> : <div className='greenSpinner' id="loaderGreen"></div>}
                </motion.div>
            ) : <></>}
            </AnimatePresence>
            </div>

        )}
    }


    return (
    <div className='background center'>
        {getStep()}
        <WalletBalance />
        {error && (
            <PixelPanel className="wallet-feedback">
                <p role="alert">{error}</p>
                {authorizationRequired && <PixelButton primary disabled={load} onClick={reconnect}>Reconnect wallet</PixelButton>}
            </PixelPanel>
        )}
        <motion.div onClick={() => {navigate('/')}} transition={{ type: "spring", duration: 1.3 }} initial={{opacity: 0 }} animate={{opacity: 1}} className='HomeButton'>
            <AnimatePresence initial={false} mode='wait'>
                { step === 0 || (step === 1 && name.length < 3) || ((step === 2 || step === 3) && path.length < 3) ? (<motion.img key={"svgSVG"} transition={{ type: "spring", duration: 1.3 }} exit={{opacity: 0}} initial={{opacity: 0 }} animate={{opacity: 1}}  className='HomeButtonDark' src={HomeSvg} alt="" />) : null}
            </AnimatePresence>
        </motion.div>
    </div>
    );
}

export default CreateNewProject;
