import React, {useRef, useState} from 'react';
import '../css/LandingPage.css';
import { useWallet } from '../utils/WalletContext';
import PageLearn from './PageLearn';
import { Link } from 'react-scroll';
import PixelIcon from '../components/PixelIcon';


const LandingPage = () => {
    const { connectWallet } = useWallet();
    const [error, setError] = useState('');
    const scrollRef = useRef(null);

    const connect = async () => {
      setError('');
      try {
        await connectWallet();
      } catch (error) {
        setError(error.message || 'Could not connect the wallet.');
      }
    };

  return (
    <div className='LandingPage'>

    <div className='backgroundStars landingPageBackground noise centerLandingPage'>
        <div className='divHeaderLandingPage center'>
            <div className='landingPageDiv'>
              <span className='fontKemco headerLandingPage'>Bonafile</span>
              <span className='fontKemco spanLandingPage'>Peer-to-peer project history</span>
            </div>

            <div className='flexButtonLandingPage'>
              <button type='button' className='connectWalletLandingPage borderPixelLandingPage fontKemco' onClick={connect}>
                  <PixelIcon name='project' size={20} /> Connect wallet
              </button>

              <Link to="pageTwo" smooth={true} duration={500} className='connectWalletLandingPage borderPixelLandingPage fontKemco'>
                  Learn more <PixelIcon name='next' size={18} />
              </Link>
            </div>
            {error && <p role="alert">{error}</p>}
        </div>
    </div>

    <div name="pageTwo" className='pageTwoLearn'>
        <PageLearn scroll={scrollRef}/>
    </div>
    </div>
  );
}

export default LandingPage;
