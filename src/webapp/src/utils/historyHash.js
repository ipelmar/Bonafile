import { AbiCoder, keccak256 } from 'ethers';

export function historyHash(changes) {
  return keccak256(AbiCoder.defaultAbiCoder().encode(['string[]'], [changes]));
}
