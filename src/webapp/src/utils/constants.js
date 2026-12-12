export const LOCAL_CHAIN_ID = 31337;
export const SEPOLIA_CHAIN_ID = 11155111;

export const DEFAULT_LOCAL_API_BASE = 'http://127.0.0.1:8000';
export const DEFAULT_LOCAL_CHAIN_RPC = 'http://127.0.0.1:8545';
export const DEFAULT_SEPOLIA_RPC = 'https://ethereum-sepolia-rpc.publicnode.com';

export const WALLET_REFRESH_INTERVAL_MS = 5000;
export const DISTRIBUTION_CLOCK_INTERVAL_MS = 1000;
export const IPFS_WAITING_HINT_DELAY_MS = 2500;
export const DOWNLOAD_URL_REVOKE_DELAY_MS = 1000;
export const LIVE_UPDATE_INITIAL_BACKOFF_MS = 500;
export const LIVE_UPDATE_MAX_BACKOFF_MS = 10000;
export const SECONDS_PER_MINUTE = 60;
export const SECONDS_PER_HOUR = 60 * SECONDS_PER_MINUTE;
export const SECONDS_PER_DAY = 24 * SECONDS_PER_HOUR;
export const VOTING_POWER_PERCENT_SCALE = 10000n;

export const SUPPORTED_NETWORKS = Object.freeze({
  [LOCAL_CHAIN_ID]: Object.freeze({
    chainName: 'Bonafile Local',
    rpcUrls: Object.freeze([DEFAULT_LOCAL_CHAIN_RPC]),
  }),
  [SEPOLIA_CHAIN_ID]: Object.freeze({
    chainName: 'Sepolia',
    rpcUrls: Object.freeze([DEFAULT_SEPOLIA_RPC]),
  }),
});
