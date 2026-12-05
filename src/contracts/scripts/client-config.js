const fs = require('node:fs');

const { address, chainId, abi } = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
if (!/^0x[0-9a-fA-F]{40}$/.test(address) || ![11155111, 31337].includes(chainId) || !Array.isArray(abi)) {
  throw new Error('Invalid Bonafile contract deployment manifest.');
}
if (process.argv[3] === 'address') {
  console.log(address);
} else if (process.argv[3] === 'abi') {
  console.log(JSON.stringify(abi));
} else if (process.argv[3] === 'chain') {
  console.log(chainId);
} else if (process.argv[3] === 'registry') {
  console.log(`${chainId}-${address.toLowerCase()}`);
} else {
  throw new Error('Unknown deployment manifest field.');
}
