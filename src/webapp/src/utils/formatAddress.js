export function formatAddress(address, startLength = 10, endLength = 4) {
  if (!address) return '';
  return `${address.slice(0, startLength)}...${address.slice(-endLength)}`;
}
