import { PixelPanel } from './PixelUI';
import React, { useEffect, useState } from 'react';
import { useWallet } from '../utils/WalletContext';
import { formatAddress } from '../utils/formatAddress';

export default function WalletBalance() {
  const { account, readWalletBalance } = useWallet();
  const [balance, setBalance] = useState(null);

  useEffect(() => {
    if (!readWalletBalance) return;
    let active = true;
    async function refresh() {
      try {
        const result = await readWalletBalance();
        if (active) setBalance(result);
      } catch {
        if (active) setBalance(null);
      }
    }
    refresh();
    window.addEventListener('focus', refresh);
    return () => {
      active = false;
      window.removeEventListener('focus', refresh);
    };
  }, [readWalletBalance]);

  if (!account || !balance) return null;
  return (
    <PixelPanel className='wallet-balance' aria-label='Wallet balance'>
      <div>{balance.eth} ETH on chain {balance.chain}</div>
      <small title={account}>{formatAddress(account, 6, 4)}</small>
      {!balance.contractAvailable && (
        <p role='alert'>The wallet’s RPC cannot see this deployment. Check the network and RPC URL in your wallet.</p>
      )}
      {balance.contractAvailable && Number(balance.eth) === 0 && (
        <p role='status'>This account needs test ETH on this network to create a project.</p>
      )}
    </PixelPanel>
  );
}
