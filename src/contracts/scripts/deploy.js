import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { artifacts, network } from 'hardhat';
import moduleDefinition from '../ignition/modules/deploy.js';

const chainIDs = { sepolia: 11155111n, localhost: 31337n, hardhat: 31337n };
const scriptDirectory = path.dirname(fileURLToPath(import.meta.url));

async function main() {
  const label = process.env.DEPLOYMENT_ID;
  if (!label || !/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,55}$/.test(label)) {
    throw new Error('Set DEPLOYMENT_ID to a release label such as dev-001.');
  }

  const connection = await network.connect();
  const expectedChainID = chainIDs[connection.networkName];
  const { chainId } = await connection.ethers.provider.getNetwork();
  if (!expectedChainID || chainId !== expectedChainID) {
    throw new Error(`Unexpected chain ${chainId} on ${connection.networkName}.`);
  }
  const [deployer] = await connection.ethers.getSigners();
  if (!deployer) throw new Error('Configure a deployer account before deploying.');

  const deploymentId = `${connection.networkName}-${label}`;
  const { tokenDistribution } = await connection.ignition.deploy(moduleDefinition, { deploymentId });
  const address = await tokenDistribution.getAddress();
  if (await connection.ethers.provider.getCode(address) === '0x') {
    throw new Error(`No contract code found at ${address} on chain ${chainId}.`);
  }

  const { abi } = await artifacts.readArtifact('RepositoryBranches');
  const output = process.env.BONAFILE_DEPLOYMENT_OUT
    || path.resolve(scriptDirectory, '..', 'deployments', `${deploymentId}.json`);
  await fs.mkdir(path.dirname(output), { recursive: true });
  await fs.writeFile(output, `${JSON.stringify({ address, chainId: Number(chainId), abi }, null, 2)}\n`);

  console.log(`Deployed RepositoryBranches to ${address}`);
  console.log(`Bonafile deployment manifest: ${output}`);
  await connection.close();
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
