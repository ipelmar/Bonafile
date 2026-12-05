import { ethers } from 'ethers';

export function historyHash(changes) {
  return ethers.utils.keccak256(ethers.utils.defaultAbiCoder.encode(['string[]'], [changes]));
}
