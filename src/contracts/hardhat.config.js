import { defineConfig } from 'hardhat/config';
import hardhatToolboxMochaEthers from '@nomicfoundation/hardhat-toolbox-mocha-ethers';
import hardhatUpgrades from '@openzeppelin/hardhat-upgrades';
import 'dotenv/config';

const rpcURL = process.env.SEPOLIA_RPC_URL || process.env.API_URL;
const privateKey = (process.env.SEPOLIA_PRIVATE_KEY || process.env.PRIVATE_KEY || '').replace(/^0x/, '');
if (privateKey && !/^[a-fA-F0-9]{64}$/.test(privateKey)) {
  throw new Error('SEPOLIA_PRIVATE_KEY must be a 32-byte hex key.');
}

export default defineConfig({
  plugins: [hardhatToolboxMochaEthers, hardhatUpgrades],
  defaultNetwork: 'hardhat',
  solidity: {
    version: '0.8.39',
    settings: { viaIR: true, optimizer: { enabled: true, runs: 1 }, evmVersion: 'cancun' },
  },
  networks: {
    hardhat: { type: 'edr-simulated', chainType: 'l1' },
    localhost: {
      type: 'http',
      chainType: 'l1',
      chainId: 31337,
      url: process.env.LOCAL_RPC_URL || 'http://127.0.0.1:8545',
    },
    ...(rpcURL ? {
      sepolia: {
        type: 'http',
        chainType: 'l1',
        chainId: 11155111,
        url: rpcURL,
        accounts: privateKey ? [`0x${privateKey}`] : [],
      },
    } : {}),
  },
});
