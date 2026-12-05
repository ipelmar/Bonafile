import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatAddress } from '../utils/formatAddress';
import AddressAvatar from './AddressAvatar';
import PixelIcon from './PixelIcon';

export default function TokenDistributionPanel({
  distribution, onChangeAmount, onDistribute, onClaim, onStart,
}) {
  const navigate = useNavigate();
  const [time, setTime] = useState(() => Math.floor(Date.now() / 1000));

  useEffect(() => {
    const timer = setInterval(() => setTime(Math.floor(Date.now() / 1000)), 1000);
    return () => clearInterval(timer);
  }, []);

  function countdown(seconds, activity) {
    if (!(seconds > 0)) return false;
    const units = [[86400, 'days'], [3600, 'hours'], [60, 'minutes'], [1, 'seconds']];
    const [unit, label] = units.find(([duration]) => seconds >= duration);
    return `${Math.floor(seconds / unit)} ${label} until ${activity} ends`;
  }

  const distributionCountdown = countdown(distribution.lastDistributionTime - time, 'distribution');
  const claimingCountdown = countdown(
    distribution.lastDistributionTime + distribution.timeLockInterval - time, 'claiming',
  );

  function formatNumber(number) {
    if (Number.isInteger(number)) {
      return number.toString();
    } else {
      let roundedNumber = number.toFixed(2);
      return parseFloat(roundedNumber).toString();
    }
  }


  return (
    <div className='lineShorter'>
      {distributionCountdown && (
        <div className='distributionData'>
          <span className='spanTimeToDistribution'>{distributionCountdown}</span>
        </div>
      )}

      <div className='distributionData'>
        {distributionCountdown && (
          <>
            <div className='divLinesDistributionData'>
              <span className='distributionBalance'>Distribution Balance</span>
              <span className='distributionBalanceBalance'>{distribution.myBalance}</span>
            </div>
            <hr className='hrLineDistribution' />
          </>
        )}

        <div className='divLinesDistributionData'>
          <span className='distributionBalance'>Project Balance</span>
          <div className='gapDistributionBalance'>
            <span className='distributionBalanceBalance'>{distribution.projectBalance}</span>
            <div className='vl' />
            <span className='distributionBalanceBalance'>
              {formatNumber(100 * (distribution.projectBalance / distribution.totalTokens))}%
            </span>
          </div>
        </div>
        <hr className='hrLineDistribution' />
        <div className='divLinesDistributionData'>
          <span className='distributionBalance'>Total Tokens</span>
          <span className='distributionBalanceBalance'>{distribution.totalTokens}</span>
        </div>
      </div>

      <div className='distribution'>
        {distributionCountdown ? (
          <>
            <div>
              <h2 className='contributor-list-heading'><PixelIcon name='team' size={21} /> Contributors <small>({distribution.addresses.length})</small></h2>
              <div className='payTokens'>
                {distribution.addresses.map(({ address, sendTo, changesOrProposalsCount }, index) => (
                  <div key={address} className='payTokensDiv'>
                    <button type='button' className='contributor-identity' onClick={() => navigate(`/${address}`)}
                      aria-label={`View contributor ${address}`}>
                      <AddressAvatar address={address} size={42} />
                      <span className='contributor-identity-details'>
                        <strong>{formatAddress(address, 6, 4)}</strong>
                        <small>{changesOrProposalsCount} {changesOrProposalsCount === 1 ? 'commit' : 'commits'}</small>
                      </span>
                    </button>

                    <div className='payTokensIncrementor'>
                      <button type='button' className='incDec' aria-label={`Remove one token for ${address}`} onClick={() => onChangeAmount(index, sendTo - 1)}>-</button>
                      <input
                        aria-label={`Voting power for ${address}`}
                        onChange={event => onChangeAmount(index, event.target.value)}
                        type='number'
                        value={sendTo}
                      />
                      <button type='button' className='incDec' aria-label={`Add one token for ${address}`} onClick={() => onChangeAmount(index, sendTo + 1)}>+</button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
            <button type='button' onClick={onDistribute} className='distributeButton'>Distribute</button>
          </>
        ) : (
          <div className='center'>
            {claimingCountdown ? (
              <>
                <h1>{claimingCountdown}</h1>
                {distribution.myPendingTokens !== 0 && (
                  <h1 onClick={onClaim} className='StartDistributeButtonOrClaim'>
                    Claim {distribution.myPendingTokens} Tokens
                  </h1>
                )}
              </>
            ) : (
              <h1 onClick={onStart} className='StartDistributeButtonOrClaim'>Start Distribution</h1>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
