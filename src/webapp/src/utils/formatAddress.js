import { getAddress } from 'ethers';

export function canonicalAddress(address) {
  if (!address) return '';
  try { return getAddress(address); } catch (_) { return String(address); }
}

export function formatAddress(address, startLength = 10, endLength = 4) {
  if (!address) return '';
  const normalized = canonicalAddress(address);
  return `${normalized.slice(0, startLength)}...${normalized.slice(-endLength)}`;
}
