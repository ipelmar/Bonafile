import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { BrowserProvider, Contract, formatEther } from 'ethers';
import { CONTRACT_ADDRESS, CONTRACT_ABI } from './SmartContract';
import { SUPPORTED_NETWORKS, WALLET_REFRESH_INTERVAL_MS } from './constants';

const WalletContext = createContext();
const expectedChain = Number(import.meta.env.VITE_CONTRACT_CHAIN_ID) || null;
export function WalletProvider({ children }) {
  const ethereum = window.ethereum;
  const [account, setAccount] = useState(null);
  const [checkingWallet, setCheckingWallet] = useState(true);
  const [checkingContract, setCheckingContract] = useState(false);
  const [contract, setContract] = useState(null);
  const [chainId, setChainId] = useState(null);
  const disconnected = useRef(false);
  const sessionVersion = useRef(0);

  useEffect(() => {
    if (!ethereum || !account) {
      setContract(null);
      setCheckingContract(false);
      return undefined;
    }
    let active = true;
    setCheckingContract(true);
    async function connectContract() {
      try {
        const provider = new BrowserProvider(ethereum);
        const signer = await provider.getSigner(account);
        const address = import.meta.env.VITE_CONTRACT_ADDRESS || CONTRACT_ADDRESS;
        const abi = import.meta.env.VITE_CONTRACT_ABI ? JSON.parse(import.meta.env.VITE_CONTRACT_ABI) : CONTRACT_ABI;
        if (active) setContract(new Contract(address, abi, signer));
      } catch (_) {
        if (active) setContract(null);
      } finally {
        if (active) setCheckingContract(false);
      }
    }
    connectContract();
    return () => { active = false; };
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
    const refreshTimer = window.setInterval(refreshWhenVisible, WALLET_REFRESH_INTERVAL_MS);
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
      ethereum.request({ method: 'eth_getCode', params: [contract.target, 'latest'] }),
    ]);
    return {
      eth: formatEther(wei),
      chain: Number(chain),
      contractAvailable: code !== '0x',
    };
  }, [ethereum, account, contract]);

  const switchNetwork = useCallback(async () => {
    const chainId = `0x${expectedChain.toString(16)}`;
    try {
      await ethereum.request({ method: 'wallet_switchEthereumChain', params: [{ chainId }] });
    } catch (error) {
      if (error.code !== 4902 || !SUPPORTED_NETWORKS[expectedChain]) throw error;
      await ethereum.request({
        method: 'wallet_addEthereumChain',
        params: [{
          chainId, ...SUPPORTED_NETWORKS[expectedChain],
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
      account, contract, checkingWallet, checkingContract, isConnected: Boolean(account), connectWallet, checkTransactionAccount,
      networkMismatch, switchNetwork, readWalletBalance, chainId, expectedChain,
      networkName: SUPPORTED_NETWORKS[expectedChain]?.chainName,
      networkRPC: SUPPORTED_NETWORKS[expectedChain]?.rpcUrls[0],
    }}>
      {children}
    </WalletContext.Provider>
  );
}

export function useWallet() {
  return useContext(WalletContext);
}
