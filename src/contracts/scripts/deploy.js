const fs = require('node:fs/promises');
const path = require('node:path');
const hre = require('hardhat');
const moduleDefinition = require('../ignition/modules/deploy');

const networks = { sepolia: 11155111n, localhost: 31337n, hardhat: 31337n };

async function main() {
  const label = process.env.DEPLOYMENT_ID;
  if (!label || !/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,55}$/.test(label)) {
    throw new Error('Set DEPLOYMENT_ID to a release label such as dev-001.');
  }

  const expected = networks[hre.network.name];
  const { chainId } = await hre.ethers.provider.getNetwork();
  if (!expected || chainId !== expected) {
    throw new Error(`Unexpected chain ${chainId} on ${hre.network.name}.`);
  }
  const [deployer] = await hre.ethers.getSigners();
  if (!deployer) throw new Error('Configure a deployer account before deploying.');

  const deploymentId = `${hre.network.name}-${label}`;
  const { tokenDistribution } = await hre.ignition.deploy(moduleDefinition, { deploymentId });
  const address = await tokenDistribution.getAddress();
  if (await hre.ethers.provider.getCode(address) === '0x') {
    throw new Error(`No contract code found at ${address} on chain ${chainId}.`);
  }

  const { abi } = await hre.artifacts.readArtifact('RepositoryBranches');
  const output = process.env.BONAFILE_DEPLOYMENT_OUT
    || path.resolve(__dirname, '..', 'deployments', `${deploymentId}.json`);
  await fs.mkdir(path.dirname(output), { recursive: true });
  const manifest = { address, chainId: Number(chainId), abi };
  await fs.writeFile(output, JSON.stringify(manifest, null, 2) + '\n');

  console.log(`Deployed RepositoryBranches to ${address}`);
  console.log(`Bonafile deployment manifest: ${output}`);
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
