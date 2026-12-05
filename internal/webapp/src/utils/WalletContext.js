import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { ethers } from 'ethers';
import { CONTRACT_ADDRESS, CONTRACT_ABI } from './SmartContract';

const WalletContext = createContext();
const expectedChain = Number(process.env.REACT_APP_CONTRACT_CHAIN_ID) || null;
const supportedNetworks = {
  31337: { chainName: 'Bonafile Local', rpcUrls: ['http://127.0.0.1:8545'] },
  11155111: { chainName: 'Sepolia', rpcUrls: ['https://ethereum-sepolia-rpc.publicnode.com'] },
};

export function WalletProvider({ children }) {
  const ethereum = window.ethereum;
  const [account, setAccount] = useState(null);
  const [checkingWallet, setCheckingWallet] = useState(true);
  const [chainId, setChainId] = useState(null);
  const disconnected = useRef(false);
  const sessionVersion = useRef(0);

  const contract = useMemo(() => {
    if (!ethereum || !account) return null;

    const provider = new ethers.providers.Web3Provider(ethereum, 'any');
    const address = process.env.REACT_APP_CONTRACT_ADDRESS || CONTRACT_ADDRESS;
    const abi = process.env.REACT_APP_CONTRACT_ABI ? JSON.parse(process.env.REACT_APP_CONTRACT_ABI) : CONTRACT_ABI;
    return new ethers.Contract(address, abi, provider.getSigner(account));
  }, [ethereum, account]);

  useEffect(() => {
    if (!ethereum) {
      setAccount(null);
      setCheckingWallet(false);
      return;
    }

    let active = true;

    function onAccountsChanged(accounts) {
      ++sessionVersion.current;
      if (!active || disconnected.current) return;
      setAccount(accounts[0] || null);
      setCheckingWallet(false);
    }

    function onDisconnect() {
      ++sessionVersion.current;
      disconnected.current = true;
      if (!active) return;
      setAccount(null);
      setCheckingWallet(false);
    }

    async function restoreSession() {
      const version = ++sessionVersion.current;
      const isCurrent = () => active && version === sessionVersion.current;
      try {
        if (disconnected.current) return;
        const accounts = await ethereum.request({ method: 'eth_accounts' });
        if (!isCurrent()) return;
        setAccount(accounts[0] || null);
        if (expectedChain) {
          const chain = await ethereum.request({ method: 'eth_chainId' });
          if (isCurrent()) setChainId(Number(chain));
        }
      } catch (error) {
        if (isCurrent() && [4100, 4900].includes(Number(error.code))) onDisconnect();
      } finally {
        if (active) setCheckingWallet(false);
      }
    }

    function onChainChanged(chain) {
      if (active) setChainId(Number(chain));
      restoreSession();
    }

    function onConnect({ chainId: chain }) {
      disconnected.current = false;
      onChainChanged(chain);
    }

    function refreshWhenVisible() {
      if (document.visibilityState === 'visible') restoreSession();
    }

    ethereum.on?.('accountsChanged', onAccountsChanged);
    ethereum.on?.('chainChanged', onChainChanged);
    ethereum.on?.('disconnect', onDisconnect);
    ethereum.on?.('connect', onConnect);
    window.addEventListener('focus', restoreSession);
    document.addEventListener('visibilitychange', refreshWhenVisible);
    const refreshTimer = window.setInterval(refreshWhenVisible, 5000);
    restoreSession();
    return () => {
      active = false;
      ethereum.removeListener?.('accountsChanged', onAccountsChanged);
      ethereum.removeListener?.('chainChanged', onChainChanged);
      ethereum.removeListener?.('disconnect', onDisconnect);
      ethereum.removeListener?.('connect', onConnect);
      window.removeEventListener('focus', restoreSession);
      document.removeEventListener('visibilitychange', refreshWhenVisible);
      window.clearInterval(refreshTimer);
    };
  }, [ethereum]);

  const connectWallet = useCallback(async ({ reauthorize = false } = {}) => {
    if (!ethereum) throw new Error('Open Bonafile in a browser with an Ethereum wallet.');
    let method = 'eth_requestAccounts';
    if (reauthorize) {
      try {
        await ethereum.request({ method: 'wallet_requestPermissions', params: [{ eth_accounts: {} }] });
        method = 'eth_accounts';
      } catch (error) {
        if (![4200, -32601].includes(Number(error.code))) throw error;
      }
    }
    const accounts = await ethereum.request({ method });
    if (!accounts[0]) throw new Error('Unlock your wallet and authorize Bonafile.');
    ++sessionVersion.current;
    disconnected.current = false;
    setAccount(accounts[0]);
    return accounts[0];
  }, [ethereum]);

  const checkTransactionAccount = useCallback(async () => {
    const accounts = await ethereum.request({ method: 'eth_accounts' });
    if (!accounts[0] || accounts[0].toLowerCase() !== account?.toLowerCase()) {
      throw Object.assign(new Error('The selected wallet account is not authorized for Bonafile.'), { code: 4100 });
    }
  }, [ethereum, account]);

  const readWalletBalance = useCallback(async () => {
    if (!ethereum || !account || !contract) return null;
    const [wei, chain, code] = await Promise.all([
      ethereum.request({ method: 'eth_getBalance', params: [account, 'latest'] }),
      ethereum.request({ method: 'eth_chainId' }),
      ethereum.request({ method: 'eth_getCode', params: [contract.address, 'latest'] }),
    ]);
    return {
      eth: ethers.utils.formatEther(wei),
      chain: Number(chain),
      contractAvailable: code !== '0x',
    };
  }, [ethereum, account, contract]);

  const switchNetwork = useCallback(async () => {
    const chainId = `0x${expectedChain.toString(16)}`;
    try {
      await ethereum.request({ method: 'wallet_switchEthereumChain', params: [{ chainId }] });
    } catch (error) {
      if (error.code !== 4902 || !supportedNetworks[expectedChain]) throw error;
      await ethereum.request({
        method: 'wallet_addEthereumChain',
        params: [{
          chainId, ...supportedNetworks[expectedChain],
          nativeCurrency: { name: 'Ether', symbol: 'ETH', decimals: 18 },
        }],
      });
      await ethereum.request({ method: 'wallet_switchEthereumChain', params: [{ chainId }] });
    }
    const chain = await ethereum.request({ method: 'eth_chainId' });
    setChainId(Number(chain));
  }, [ethereum]);

  const networkMismatch = Boolean(account && expectedChain && chainId !== expectedChain);
  return (
    <WalletContext.Provider value={{
      account, contract, checkingWallet, isConnected: Boolean(account), connectWallet, checkTransactionAccount,
      networkMismatch, switchNetwork, readWalletBalance, chainId, expectedChain,
      networkName: supportedNetworks[expectedChain]?.chainName,
      networkRPC: supportedNetworks[expectedChain]?.rpcUrls[0],
    }}>
      {children}
    </WalletContext.Provider>
  );
}

export function useWallet() {
  return useContext(WalletContext);
}
