import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatAddress } from '../utils/formatAddress';
import AddressAvatar from './AddressAvatar';
import PixelIcon from './PixelIcon';
import { EntranceBox, PixelButton } from './PixelUI';
import { DISTRIBUTION_CLOCK_INTERVAL_MS, SECONDS_PER_DAY, SECONDS_PER_HOUR, SECONDS_PER_MINUTE } from '../utils/constants';

export default function TokenDistributionPanel({
  distribution, onChangeAmount, onDistribute, onClaim, onStart,
}) {
  const navigate = useNavigate();
  const [time, setTime] = useState(() => Math.floor(Date.now() / 1000));

  useEffect(() => {
    const timer = setInterval(() => setTime(Math.floor(Date.now() / 1000)), DISTRIBUTION_CLOCK_INTERVAL_MS);
    return () => clearInterval(timer);
  }, []);

  function formatCountdown(seconds) {
    if (!(seconds > 0)) return null;
    const remaining = Math.ceil(seconds);
    const days = Math.floor(remaining / SECONDS_PER_DAY);
    const hours = Math.floor((remaining % SECONDS_PER_DAY) / SECONDS_PER_HOUR);
    const minutes = Math.floor((remaining % SECONDS_PER_HOUR) / SECONDS_PER_MINUTE);
    const secs = remaining % 60;
    if (days) return `${days}d ${hours}h`;
    if (hours) return `${hours}:${String(minutes).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
    return `${String(minutes).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
  }

  const distributionSeconds = distribution.lastDistributionTime - time;
  const distributionCountdown = formatCountdown(distributionSeconds);
  const claimingActivity = distribution.lastDistributionTime > time
    ? 'Claiming opens in'
    : 'Claiming closes in';
  const claimingCountdown = formatCountdown(distribution.lastDistributionTime + distribution.timeLockInterval - time);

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
        <EntranceBox as='div' order={1} className='distributionData round-countdown' aria-live='off'>
          <PixelIcon name='clock' size={24} />
          <div className='round-countdown-copy'>
            <span>Round closes in</span>
            <time dateTime={`PT${Math.ceil(distributionSeconds)}S`}>{distributionCountdown}</time>
          </div>
        </EntranceBox>
      )}

      <EntranceBox as='div' order={2} className='distributionData'>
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
      </EntranceBox>

      <EntranceBox as='div' order={3} className='distribution'>
        <header className='distribution-heading'>
          <h2>Token distribution</h2>
          <span className={`distribution-status ${distributionCountdown ? 'is-open' : claimingCountdown && distribution.lastDistributionTime <= time ? 'is-claiming' : ''}`}>
            {distributionCountdown ? 'Open' : claimingCountdown && distribution.lastDistributionTime <= time ? 'Claiming' : 'Ready'}
          </span>
        </header>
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
            <PixelButton primary type='button' onClick={onDistribute} className='distribution-action'>
              <PixelIcon name='sparkle' size={18} /> Distribute tokens
            </PixelButton>
          </>
        ) : (
          <div className='distribution-empty-state'>
            {claimingCountdown ? (
              <>
                <div className='claiming-countdown'>
                  <PixelIcon name='clock' size={20} />
                  <span>{claimingActivity}</span>
                  <time>{claimingCountdown}</time>
                </div>
                {distribution.myPendingTokens !== 0 && (
                  <PixelButton primary type='button' onClick={onClaim} className='distribution-action'>
                    Claim {distribution.myPendingTokens} tokens
                  </PixelButton>
                )}
              </>
            ) : (
              <>
                <p>No distribution is active.</p>
                <dl className='distribution-round-info'>
                  <div><dt>Round status</dt><dd>Ready to start</dd></div>
                  <div><dt>Your available power</dt><dd>{distribution.myBalance ?? '—'}</dd></div>
                </dl>
                <PixelButton primary type='button' onClick={onStart} className='distribution-action'>
                  Start distribution
                </PixelButton>
              </>
            )}
          </div>
        )}
      </EntranceBox>
    </div>
  );
}
