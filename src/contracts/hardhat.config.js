require('@nomicfoundation/hardhat-toolbox');
require('@nomicfoundation/hardhat-ignition-ethers');
require('dotenv').config({ path: require('node:path').join(__dirname, '.env') });

const { subtask } = require('hardhat/config');
const { TASK_COMPILE_SOLIDITY_GET_SOLC_BUILD } = require('hardhat/builtin-tasks/task-names');

const solidity = '0.8.24';

subtask(TASK_COMPILE_SOLIDITY_GET_SOLC_BUILD).setAction(async ({ solcVersion }, _hre, runSuper) => {
  if (solcVersion !== solidity) return runSuper();
  return {
    compilerPath: require.resolve('solc/soljson.js'),
    isSolcJs: true,
    version: solcVersion,
    longVersion: require('solc').version(),
  };
});

const rpcURL = process.env.SEPOLIA_RPC_URL || process.env.API_URL;
const privateKey = (process.env.SEPOLIA_PRIVATE_KEY || process.env.PRIVATE_KEY || '').replace(/^0x/, '');
if (privateKey && !/^[a-fA-F0-9]{64}$/.test(privateKey)) {
  throw new Error('SEPOLIA_PRIVATE_KEY must be a 32-byte hex key.');
}

module.exports = {
  solidity: { version: solidity, settings: { viaIR: true, optimizer: { enabled: true, runs: 1 } } },
  networks: {
    localhost: { chainId: 31337, url: process.env.LOCAL_RPC_URL || 'http://127.0.0.1:8545' },
    ...(rpcURL ? { sepolia: {
      chainId: 11155111,
      url: rpcURL,
      accounts: privateKey ? [`0x${privateKey}`] : [],
    } } : {}),
  },
};
