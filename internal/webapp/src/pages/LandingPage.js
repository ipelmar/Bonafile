import React, {useRef, useState} from 'react';
import '../css/LandingPage.css';
import { useWallet } from '../utils/WalletContext';
import PageLearn from './PageLearn';
import { Link } from 'react-scroll';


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
              <span className='fontKemco headerLandingPage'>Angarium</span>
              <span className='fontKemco spanLandingPage'>A web3 version control protocol</span>
            </div>

            <div className='flexButtonLandingPage'>
              <div className='connectWalletLandingPage borderPixelLandingPage fontKemco'>
                  <span onClick={connect}>connect wallet</span>
              </div>

              <Link to="pageTwo" smooth={true} duration={500}>
              <div className='connectWalletLandingPage borderPixelLandingPage fontKemco'>
                  <span>Learn More</span>
              </div>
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
